//go:build windows

package main

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 모니터 입력 소스를 정하는 VCP 코드 (MCCS 표준).
const vcpInputSource = 0x60

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	dxva2  = windows.NewLazySystemDLL("dxva2.dll")

	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")

	procGetNumberOfPhysicalMonitors = dxva2.NewProc("GetNumberOfPhysicalMonitorsFromHMONITOR")
	procGetPhysicalMonitors         = dxva2.NewProc("GetPhysicalMonitorsFromHMONITOR")
	procDestroyPhysicalMonitors     = dxva2.NewProc("DestroyPhysicalMonitors")
	procSetVCPFeature               = dxva2.NewProc("SetVCPFeature")
	procGetVCPFeature               = dxva2.NewProc("GetVCPFeatureAndVCPFeatureReply")
	procGetCapabilitiesLength       = dxva2.NewProc("GetCapabilitiesStringLength")
	procCapabilitiesRequest         = dxva2.NewProc("CapabilitiesRequestAndCapabilitiesReply")
)

// PHYSICAL_MONITOR (HANDLE + WCHAR[128])
type physicalMonitor struct {
	handle windows.Handle
	desc   [128]uint16
}

type monitor struct {
	index  int
	handle windows.Handle
	name   string
}

// withMonitors 는 연결된 모든 물리 모니터의 핸들을 열어 fn 에 넘기고, 끝나면 닫는다.
func withMonitors(fn func([]monitor) error) error {
	var hmons []uintptr
	cb := windows.NewCallback(func(hmon, hdc, rect, lparam uintptr) uintptr {
		hmons = append(hmons, hmon)
		return 1
	})
	procEnumDisplayMonitors.Call(0, 0, cb, 0)

	var all []monitor
	var opened [][]physicalMonitor
	defer func() {
		for _, pms := range opened {
			procDestroyPhysicalMonitors.Call(uintptr(len(pms)), uintptr(unsafe.Pointer(&pms[0])))
		}
	}()

	for _, h := range hmons {
		var n uint32
		if r, _, _ := procGetNumberOfPhysicalMonitors.Call(h, uintptr(unsafe.Pointer(&n))); r == 0 || n == 0 {
			continue
		}
		pms := make([]physicalMonitor, n)
		if r, _, _ := procGetPhysicalMonitors.Call(h, uintptr(n), uintptr(unsafe.Pointer(&pms[0]))); r == 0 {
			continue
		}
		opened = append(opened, pms)
		for _, pm := range pms {
			all = append(all, monitor{index: len(all), handle: pm.handle, name: windows.UTF16ToString(pm.desc[:])})
		}
	}
	if len(all) == 0 {
		return fmt.Errorf("DDC/CI 로 제어할 수 있는 모니터를 찾지 못했습니다.\n모니터 메뉴(OSD)에서 DDC/CI 가 켜져 있는지 확인해 주세요")
	}
	return fn(all)
}

// pick 은 설정의 monitorIndex(-1 이면 전부)에 맞는 모니터만 고른다.
func pick(all []monitor, index int) ([]monitor, error) {
	if index < 0 {
		return all, nil
	}
	if index >= len(all) {
		return nil, fmt.Errorf("monitorIndex %d 인 모니터가 없습니다 (연결된 모니터 %d대)", index, len(all))
	}
	return []monitor{all[index]}, nil
}

// switchInput 은 모니터의 입력 소스를 value 로 바꾼다.
func switchInput(monitorIndex int, value uint32) error {
	return withMonitors(func(all []monitor) error {
		targets, err := pick(all, monitorIndex)
		if err != nil {
			return err
		}
		ok := 0
		var errs []string
		for _, m := range targets {
			r, _, e := procSetVCPFeature.Call(uintptr(m.handle), vcpInputSource, uintptr(value))
			if r == 0 {
				errs = append(errs, fmt.Sprintf("모니터 %d (%s): %v", m.index, m.name, e))
				continue
			}
			ok++
		}
		if ok == 0 {
			return fmt.Errorf("입력 전환 명령이 받아들여지지 않았습니다.\n%s", strings.Join(errs, "\n"))
		}
		return nil
	})
}

// describeMonitors 는 모니터마다 지금 입력값과 지원하는 입력값 목록을 글로 만든다.
func describeMonitors() (string, error) {
	var b strings.Builder
	err := withMonitors(func(all []monitor) error {
		for _, m := range all {
			fmt.Fprintf(&b, "모니터 %d: %s\n", m.index, m.name)
			var typ, cur, max uint32
			r, _, e := procGetVCPFeature.Call(uintptr(m.handle), vcpInputSource,
				uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&cur)), uintptr(unsafe.Pointer(&max)))
			if r == 0 {
				fmt.Fprintf(&b, "  지금 입력: 읽지 못함 (%v)\n", e)
			} else {
				fmt.Fprintf(&b, "  지금 입력: %d (0x%02X) %s\n", cur, cur, inputName(cur))
			}
			if vals := supportedInputs(m.handle); len(vals) > 0 {
				b.WriteString("  지원하는 입력:")
				for _, v := range vals {
					fmt.Fprintf(&b, " %d%s", v, inputLabel(v))
				}
				b.WriteString("\n")
			}
			b.WriteString("\n")
		}
		return nil
	})
	return b.String(), err
}

// supportedInputs 는 모니터 capabilities 문자열에서 60(...) 부분을 읽는다.
func supportedInputs(h windows.Handle) []uint32 {
	var n uint32
	if r, _, _ := procGetCapabilitiesLength.Call(uintptr(h), uintptr(unsafe.Pointer(&n))); r == 0 || n == 0 {
		return nil
	}
	buf := make([]byte, n)
	if r, _, _ := procCapabilitiesRequest.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(n)); r == 0 {
		return nil
	}
	return parseInputCaps(strings.ToUpper(strings.TrimRight(string(buf), "\x00")))
}

func parseInputCaps(caps string) []uint32 {
	vcp := strings.Index(caps, "VCP(")
	if vcp < 0 {
		return nil
	}
	s := caps[vcp:]
	i := strings.Index(s, " 60(")
	if i < 0 {
		i = strings.Index(s, "(60(")
	}
	if i < 0 {
		return nil
	}
	s = s[i+4:]
	end := strings.Index(s, ")")
	if end < 0 {
		return nil
	}
	var out []uint32
	for _, f := range strings.Fields(s[:end]) {
		var v uint32
		if _, err := fmt.Sscanf(f, "%x", &v); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func inputName(v uint32) string {
	switch v {
	case 1:
		return "VGA-1"
	case 2:
		return "VGA-2"
	case 3:
		return "DVI-1"
	case 4:
		return "DVI-2"
	case 15:
		return "DisplayPort-1"
	case 16:
		return "DisplayPort-2"
	case 17:
		return "HDMI-1"
	case 18:
		return "HDMI-2"
	case 27:
		return "USB-C"
	}
	return ""
}

func inputLabel(v uint32) string {
	if n := inputName(v); n != "" {
		return "(" + n + ")"
	}
	return ""
}
