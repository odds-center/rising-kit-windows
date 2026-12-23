//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000

	wmHotkey = 0x0312
	wmApp    = 0x8000
)

var (
	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procGetMessage         = user32.NewProc("GetMessageW")
	procPostThreadMessage  = user32.NewProc("PostThreadMessageW")
	procPeekMessage        = user32.NewProc("PeekMessageW")
)

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
	private uint32
}

// 전역 단축키는 등록한 스레드의 메시지 큐로만 들어오므로, 고정된 OS 스레드 하나에서 등록·해제·수신을 모두 한다.
type hotkeys struct {
	tid     uint32
	onFire  func(Target)
	pending []Target
	result  chan []string
}

func startHotkeys(onFire func(Target)) *hotkeys {
	h := &hotkeys{onFire: onFire, result: make(chan []string)}
	ready := make(chan struct{})
	go h.loop(ready)
	<-ready
	return h
}

// apply 는 단축키를 targets 기준으로 다시 등록하고, 등록하지 못한 것의 설명을 돌려준다.
func (h *hotkeys) apply(targets []Target) []string {
	h.pending = targets
	procPostThreadMessage.Call(uintptr(h.tid), wmApp, 0, 0)
	return <-h.result
}

func (h *hotkeys) loop(ready chan struct{}) {
	runtime.LockOSThread()
	h.tid = windows.GetCurrentThreadId()
	var m winMsg
	// 메시지 큐를 만들어 두어야 PostThreadMessage 가 버려지지 않는다.
	procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0)
	close(ready)

	var active []Target
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		switch m.message {
		case wmApp:
			for i := range active {
				procUnregisterHotKey.Call(0, uintptr(i+1))
			}
			active = h.pending
			var errs []string
			for i, t := range active {
				if strings.TrimSpace(t.Hotkey) == "" {
					continue
				}
				mods, vk, err := parseHotkey(t.Hotkey)
				if err != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", t.Name, err))
					continue
				}
				if r, _, _ := procRegisterHotKey.Call(0, uintptr(i+1), uintptr(mods|modNoRepeat), uintptr(vk)); r == 0 {
					errs = append(errs, fmt.Sprintf("%s: %s 는 다른 프로그램이 이미 쓰고 있습니다", t.Name, t.Hotkey))
				}
			}
			h.result <- errs
		case wmHotkey:
			if i := int(m.wParam) - 1; i >= 0 && i < len(active) {
				go h.onFire(active[i])
			}
		}
	}
}

// parseHotkey 는 "Ctrl+Alt+M", "Win+Shift+F9" 같은 글을 수식키와 가상 키 코드로 바꾼다.
func parseHotkey(s string) (mods uint32, vk uint32, err error) {
	parts := strings.Split(s, "+")
	for i, p := range parts {
		p = strings.ToUpper(strings.TrimSpace(p))
		last := i == len(parts)-1
		switch p {
		case "CTRL", "CONTROL":
			mods |= modControl
		case "ALT":
			mods |= modAlt
		case "SHIFT":
			mods |= modShift
		case "WIN", "WINDOWS":
			mods |= modWin
		default:
			if !last {
				return 0, 0, fmt.Errorf("알 수 없는 수식키 %q", p)
			}
			vk, err = keyCode(p)
			if err != nil {
				return 0, 0, err
			}
		}
	}
	if vk == 0 {
		return 0, 0, fmt.Errorf("%q 에 일반 키가 없습니다", s)
	}
	if mods == 0 {
		return 0, 0, fmt.Errorf("%q 에 Ctrl·Alt·Shift·Win 중 하나는 있어야 합니다", s)
	}
	return mods, vk, nil
}

func keyCode(k string) (uint32, error) {
	if len(k) == 1 && (k[0] >= 'A' && k[0] <= 'Z' || k[0] >= '0' && k[0] <= '9') {
		return uint32(k[0]), nil
	}
	if strings.HasPrefix(k, "F") {
		var n int
		if _, err := fmt.Sscanf(k, "F%d", &n); err == nil && n >= 1 && n <= 24 {
			return uint32(0x70 + n - 1), nil
		}
	}
	named := map[string]uint32{
		"LEFT": 0x25, "UP": 0x26, "RIGHT": 0x27, "DOWN": 0x28,
		"SPACE": 0x20, "HOME": 0x24, "END": 0x23, "PAGEUP": 0x21, "PAGEDOWN": 0x22,
		"INSERT": 0x2D, "DELETE": 0x2E, "PAUSE": 0x13,
		"`": 0xC0, "-": 0xBD, "=": 0xBB, "[": 0xDB, "]": 0xDD, ";": 0xBA, "'": 0xDE, ",": 0xBC, ".": 0xBE, "/": 0xBF, "\\": 0xDC,
	}
	if v, ok := named[k]; ok {
		return v, nil
	}
	return 0, fmt.Errorf("알 수 없는 키 %q", k)
}
