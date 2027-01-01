# Spec v0.2.0 / plan 01: 뼈대와 도구

상태: 승인 대기
intent: [v0.2.0](../../intent/v0.2.0.md)
브랜치: `feat/v0.2.0-skeleton` (스택: `docs/v0.2.0-intent` 위)

## 목적

`blogd serve`가 뜨고 `/healthz`에 답한다. 이후 모든 Go 코드가 로컬과 CI에서 같은 검사를 받는다.

## 변경 범위

- `apps/server/`: `go.mod`, `cmd/blogd/`, `internal/config/`, `internal/http/`
- `.github/workflows/ci.yml`(Go 작업이 실제로 도는지), `.github/dependabot.yml`(gomod 켜기)
- `apps/server/README.md`, `docs/INSTALLATION.md`, `docker/.env.example`

## 작업 단위 (커밋 단위)

- [ ] `build(server): start go module` `go 1.27`
- [ ] `feat(server): load configuration from environment` 빠진 값은 이름을 모두 모아 한 번에 알린다. 비밀값은 로그와 오류에 찍지 않는다
- [ ] `feat(server): serve health endpoints` `serve`, `healthcheck`, 시간 제한, 종료 신호를 받으면 처리 중인 요청을 마치고 멈춤
- [ ] `feat(server): log requests` `slog` JSON. 경로, 상태, 걸린 시간
- [ ] `ci: run go checks` 이미 있는 Go 작업 확인, `govulncheck` 추가
- [ ] `docs: describe running the server`

명령은 표준 `flag`로 나눈다. CLI 라이브러리를 들이지 않는다. `/readyz`는 DB가 생기는 plan 02에서 만든다.

## 테스트

- 단위/통합 (Claude): 설정의 기본값, 빠진 값, 잘못된 값. 비밀값이 오류에 나오지 않는 것. 종료할 때 진행 중인 요청이 끝나는 것
- 시나리오/기능 (Gemini): 해당 없음

## 리뷰

- 구현: Claude. 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 시간 제한, 종료 처리, 비밀값 노출

## 완료 기준

- [ ] `go run ./cmd/blogd serve`가 뜨고 `healthcheck`가 0으로 끝난다
- [ ] pre-commit 훅과 CI에서 golangci-lint가 실제로 돈다
