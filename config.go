//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Target 은 메뉴·단축키 하나가 보낼 입력 전환 명령.
type Target struct {
	Name   string `json:"name"`   // 메뉴에 보일 이름
	Input  uint32 `json:"input"`  // VCP 0x60 에 쓸 값 (DP1=15, DP2=16, HDMI1=17, HDMI2=18)
	Hotkey string `json:"hotkey"` // 예: "Ctrl+Alt+M". 비우면 단축키 없음
}

type Config struct {
	// -1 이면 DDC 를 받는 모든 모니터에 보낸다. 모니터가 여럿이면 "모니터 정보 보기" 에서 번호를 확인해 넣는다.
	MonitorIndex int      `json:"monitorIndex"`
	Targets      []Target `json:"targets"`
}

func defaultConfig() Config {
	return Config{
		MonitorIndex: -1,
		Targets: []Target{
			{Name: "맥북으로 (HDMI 1)", Input: 17, Hotkey: "Shift+Alt+PageUp"},
			{Name: "윈도우로 (DisplayPort 1)", Input: 15, Hotkey: ""},
		},
	}
}

func configPath() string {
	dir, err := os.UserConfigDir() // %APPDATA%
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "RisingKit", "config.json")
}

// loadConfig 는 설정 파일을 읽는다. 없으면 기본값으로 만들어 둔다.
func loadConfig() (Config, error) {
	p := configPath()
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		c := defaultConfig()
		return c, saveConfig(c)
	}
	if err != nil {
		return defaultConfig(), err
	}
	c := Config{MonitorIndex: -1}
	if err := json.Unmarshal(data, &c); err != nil {
		return defaultConfig(), errors.New("설정 파일을 읽지 못했습니다: " + err.Error())
	}
	return c, nil
}

func saveConfig(c Config) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(p, data, 0o644)
}
