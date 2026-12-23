//go:build windows

// Rising Kit for Windows — 트레이에 머무는 작은 유틸리티.
// 첫 기능: 단축키 하나로 모니터 입력 소스(DDC/CI) 바꾸기.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed assets/icon.ico
var iconData []byte

const appName = "Rising Kit"

var (
	mu   sync.Mutex
	cfg  Config
	keys *hotkeys

	// 메뉴를 다시 그릴 때 이전 메뉴의 클릭 대기 고루틴을 끝내기 위한 신호.
	menuDone chan struct{}
)

func main() {
	// 명령줄로도 쓸 수 있게: RisingKit.exe switch 17 / RisingKit.exe info
	if len(os.Args) > 1 {
		os.Exit(runCLI(os.Args[1:]))
	}

	name, _ := windows.UTF16PtrFromString("Local\\RisingKitForWindows")
	if _, err := windows.CreateMutex(nil, false, name); err == windows.ERROR_ALREADY_EXISTS {
		alert("Rising Kit 이 이미 실행 중입니다. 작업 표시줄 오른쪽 트레이 아이콘을 확인해 주세요.", false)
		return
	}
	systray.Run(onReady, func() {})
}

func runCLI(args []string) int {
	c, _ := loadConfig()
	switch args[0] {
	case "switch":
		if len(args) < 2 {
			alert("사용법: RisingKit.exe switch <입력값>  (예: switch 17)", true)
			return 2
		}
		v, err := strconv.ParseUint(args[1], 0, 32)
		if err != nil {
			alert("입력값은 숫자여야 합니다: "+args[1], true)
			return 2
		}
		if err := switchInput(c.MonitorIndex, uint32(v)); err != nil {
			alert(err.Error(), true)
			return 1
		}
		return 0
	case "info":
		showInfo()
		return 0
	}
	alert("알 수 없는 명령: "+args[0]+"\n쓸 수 있는 명령: switch <입력값>, info", true)
	return 2
}

func onReady() {
	systray.SetIcon(iconData)
	systray.SetTitle(appName)
	systray.SetTooltip(appName + " — 모니터 입력 전환")

	keys = startHotkeys(func(t Target) {
		mu.Lock()
		idx := cfg.MonitorIndex
		mu.Unlock()
		if err := switchInput(idx, t.Input); err != nil {
			alert(t.Name+"\n\n"+err.Error(), true)
		}
	})
	reload(false)
}

// reload 는 설정을 다시 읽고 단축키와 메뉴를 새로 만든다.
func reload(announce bool) {
	c, err := loadConfig()
	if err != nil {
		alert(err.Error()+"\n\n기본 설정으로 실행합니다.", true)
	}
	mu.Lock()
	cfg = c
	mu.Unlock()

	errs := keys.apply(c.Targets)
	buildMenu(c)

	switch {
	case len(errs) > 0:
		alert("등록하지 못한 단축키가 있습니다.\n\n"+strings.Join(errs, "\n")+"\n\n설정 파일에서 다른 단축키로 바꿔 주세요.", true)
	case announce:
		alert("설정을 다시 읽었습니다.", false)
	}
}

func buildMenu(c Config) {
	if menuDone != nil {
		close(menuDone)
	}
	done := make(chan struct{})
	menuDone = done
	systray.ResetMenu()

	onClick := func(item *systray.MenuItem, fn func()) {
		go func() {
			for {
				select {
				case <-item.ClickedCh:
					fn()
				case <-done:
					return
				}
			}
		}()
	}

	for _, t := range c.Targets {
		t := t
		label := t.Name
		if t.Hotkey != "" {
			label += "\t" + t.Hotkey
		}
		item := systray.AddMenuItem(label, fmt.Sprintf("입력값 %d 로 전환", t.Input))
		onClick(item, func() {
			if err := switchInput(c.MonitorIndex, t.Input); err != nil {
				alert(t.Name+"\n\n"+err.Error(), true)
			}
		})
	}

	systray.AddSeparator()
	onClick(systray.AddMenuItem("모니터 정보 보기", "지금 입력값과 지원하는 입력값"), showInfo)
	onClick(systray.AddMenuItem("설정 파일 열기", configPath()), openConfig)
	onClick(systray.AddMenuItem("설정 다시 읽기", ""), func() { reload(true) })

	auto := systray.AddMenuItemCheckbox("윈도우 시작할 때 실행", "", autostartEnabled())
	onClick(auto, func() {
		on := !auto.Checked()
		if err := setAutostart(on); err != nil {
			alert("시작 프로그램 설정을 바꾸지 못했습니다: "+err.Error(), true)
			return
		}
		if on {
			auto.Check()
		} else {
			auto.Uncheck()
		}
	})

	systray.AddSeparator()
	onClick(systray.AddMenuItem("종료", ""), systray.Quit)
}

func showInfo() {
	text, err := describeMonitors()
	if err != nil {
		alert(err.Error(), true)
		return
	}
	text += "설정 파일의 targets 에 있는 input 값을 위 목록에 맞춰 바꾸면 됩니다.\n" +
		"(DisplayPort-1=15, DisplayPort-2=16, HDMI-1=17, HDMI-2=18 이 표준)"
	alert(text, false)
}

func openConfig() {
	verb, _ := windows.UTF16PtrFromString("open")
	exe, _ := windows.UTF16PtrFromString("notepad.exe")
	arg, _ := windows.UTF16PtrFromString(`"` + configPath() + `"`)
	windows.ShellExecute(0, verb, exe, arg, nil, windows.SW_SHOWNORMAL)
}

func alert(text string, isError bool) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(appName)
	var flags uint32 = windows.MB_OK | windows.MB_SETFOREGROUND
	if isError {
		flags |= windows.MB_ICONWARNING
	} else {
		flags |= windows.MB_ICONINFORMATION
	}
	windows.MessageBox(0, t, c, flags)
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("RisingKit")
	return err == nil
}

func setAutostart(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		return k.DeleteValue("RisingKit")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("RisingKit", `"`+exe+`"`)
}
