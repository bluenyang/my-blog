# Handoff 2027-01-02: server 뼈대 (v0.2.0 / plan 01)

관련: [spec](../spec/v0.2.0/plan-01-skeleton.md) / 브랜치 `feat/v0.2.0-skeleton`

## 한 일

- `blogd serve | healthcheck | version`, 환경변수 설정, 요청 로그, 정상 종료
- CI에서 Go 린트, 포맷, 테스트, `govulncheck`가 돈다. dependabot의 gomod를 켰다
- 서버 이미지를 로컬에서 만들어 healthcheck와 정상 종료를 확인했다

## 남은 일

- `/readyz`, 꼭 필요한 설정값과 비밀값 처리: plan 02

## 막힌 곳, 주의할 점

- Go는 `~/.local/go/bin`에 있다. `go.mod`의 `toolchain`이 1.27.5를 받아 쓴다
- 이 머신의 18080 포트는 다른 프로그램이 쓴다

## 다음 작업자가 먼저 볼 것

- [plan 02](../spec/v0.2.0/plan-02-schema.md)
