# Spec v0.2.0 / plan 01: 뼈대와 도구

상태: 구현 끝 (2027-01-02)
intent: [v0.2.0](../../intent/v0.2.0.md)
브랜치: `feat/v0.2.0-skeleton` (스택: `docs/v0.2.0-intent` 위)

## 목적

`blogd serve`가 뜨고 `/healthz`에 답한다. 이후 모든 Go 코드가 로컬과 CI에서 같은 검사를 받는다.

## 변경 범위

- `apps/server/`: `go.mod`, `cmd/blogd/`, `internal/config/`, `internal/api/`
- `.github/workflows/ci.yml`(Go 작업이 실제로 도는지), `.github/dependabot.yml`(gomod 켜기)
- `apps/server/README.md`, `docs/INSTALLATION.md`, `docker/.env.example`

## 작업 단위 (커밋 단위)

- [x] `build(server): start go module` `go 1.27`. `toolchain`은 표준 라이브러리 취약점이 고쳐진 1.27.5
- [x] `feat(server): load configuration from environment` 잘못된 값은 모두 모아 한 번에 알린다. 꼭 필요한 값과 비밀값은 그것을 처음 쓰는 plan 02에서 더한다
- [x] `feat(server): serve health endpoints` `serve`, `healthcheck`, 시간 제한, 종료 신호를 받으면 처리 중인 요청을 마치고 멈춤
- [x] `feat(server): log requests` `slog` JSON. 경로, 상태, 걸린 시간
- [x] `ci: run go checks` 이미 있는 Go 작업 확인, `govulncheck` 추가
- [x] `docs: describe running the server`

명령은 표준 `flag`로 나눈다. CLI 라이브러리를 들이지 않는다. `/readyz`는 DB가 생기는 plan 02에서 만든다.

## 테스트

- 단위/통합 (Claude): 설정의 기본값, 잘못된 값. 종료할 때 진행 중인 요청이 끝나는 것
- 시나리오/기능 (Gemini): 해당 없음

## 리뷰

- 구현: Claude. 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 시간 제한, 종료 처리

## 완료 기준

- [x] `go run ./cmd/blogd serve`가 뜨고 `healthcheck`가 0으로 끝난다
- [x] pre-commit 훅과 CI에서 golangci-lint가 실제로 돈다
