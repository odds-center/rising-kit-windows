# Rising Kit for Windows

윈도우 트레이에 머무는 작은 유틸리티. 맥용 [Rising Kit](https://github.com/odds-center/rising-kit)의 윈도우 짝.

## 기능

- **모니터 입력 전환** — 단축키나 트레이 메뉴로 모니터 입력(DP·HDMI 등)을 바꾼다 (DDC/CI, VCP 0x60).
  - 기본 단축키: `Shift+Alt+PageUp` → HDMI 1(맥북으로). 맥의 Rising Kit 은 같은 키 `Shift+Opt+PageUp` 으로 윈도우로 넘긴다.
  - "윈도우로" 는 트레이 메뉴에만 있다 (단축키 없음).
  - 트레이 메뉴 "모니터 정보 보기" 에서 지금 입력값과 모니터가 지원하는 입력값을 볼 수 있다.
- 윈도우 시작할 때 실행 켜기·끄기 (트레이 메뉴)

## 설치

`RisingKit.exe` 를 아무 폴더에 두고 실행. 설치 과정 없음. (ARM 윈도우는 `RisingKit-arm64.exe`)
서명하지 않은 개인용 빌드라 처음 실행할 때 SmartScreen 이 막으면 "추가 정보 → 실행" 을 누른다.

모니터 메뉴(OSD)에서 **DDC/CI** 가 켜져 있어야 한다.

## 설정

`%APPDATA%\RisingKit\config.json` (트레이 메뉴 "설정 파일 열기"). 고친 뒤 "설정 다시 읽기".

```json
{
  "monitorIndex": -1,
  "targets": [
    { "name": "맥북으로 (HDMI 1)", "input": 17, "hotkey": "Shift+Alt+PageUp" },
    { "name": "윈도우로 (DisplayPort 1)", "input": 15, "hotkey": "" }
  ]
}
```

- `monitorIndex`: `-1` 이면 모든 모니터에 보낸다. 모니터가 여럿이면 "모니터 정보 보기" 의 번호를 넣는다.
- `input`: 표준값 DP1=15, DP2=16, HDMI1=17, HDMI2=18, USB-C=27. 모니터마다 다를 수 있으니 "모니터 정보 보기" 로 확인.
- `hotkey`: `Ctrl`·`Alt`·`Shift`·`Win` + 키(A–Z, 0–9, F1–F24, 화살표, PageUp·PageDown 등). 비우면 단축키 없음.

명령줄: `RisingKit.exe switch 17`, `RisingKit.exe info`

## 빌드

Go 만 있으면 맥·리눅스에서도 된다.

```bash
./scripts/build.sh   # dist/RisingKit.exe, dist/RisingKit-arm64.exe
```
