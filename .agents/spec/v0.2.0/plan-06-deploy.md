# Spec v0.2.0 / plan 06: 배포

상태: 구현 끝, 배포 대기 (2027-01-02)
intent: [v0.2.0](../../intent/v0.2.0.md)
브랜치: `build/v0.2.0-deploy` (스택: plan 05 위)

## 목적

server 이미지를 만들어 스테이징에서 돌린다.

## 변경 범위

- `apps/server/Containerfile`, `docker/*.yaml`, `docker/.env.example`, `docker/Caddyfile`
- `.github/workflows/release.yml`
- `docs/INSTALLATION.md`, `docs/ARCHITECTURE.md`
- 연습하다 더한 것: `test/script/gateway.sh`와 CI 단계. 접근 제한이 처음부터 듣지 않던 것을 찾아 고쳤다

## 작업 단위 (커밋 단위)

- [x] `build(server): verify the server image` 이미지로 `migrate`, `import`, `serve`, `healthcheck`를 돌려 본다
- [x] `build(docker): run the server without web` web은 프로필로 나누고, gateway는 web이 없어도 server로 넘긴다
- [x] `ci: release only the apps that exist`
- [x] `docs: describe the first staging deploy` DB와 버킷 만들기, `.env`, 마이그레이션, 가져오기, 확인, 되돌리기

## 사람이 하는 것

에이전트는 릴리스와 배포를 스스로 시작하지 않는다.

1. 머지한 뒤 release를 `dryrun=true`로, 이어서 `dryrun=false`로 실행 (지시하면 `gh`로 시작)
2. 스테이징 DB, 버킷, `.env` 만들기
3. 문서의 명령으로 띄우기

## 테스트

- 단위/통합 (Claude): 로컬에서 compose 세 조합의 `config`, 이미지로 전체 흐름, server만 띄운 gateway의 응답
- 시나리오/기능 (Gemini): 해당 없음

## 리뷰

- 구현: Claude. 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 이미지에 들어간 비밀값, root로 도는지, 되돌리는 방법

## 완료 기준

- [x] 로컬에서 이미지만으로 전체 흐름이 된다
- [ ] release의 dryrun이 통과한다
- [ ] 스테이징에서 `/readyz`와 `snapshot`이 응답한다 (사람이 배포한 뒤 확인)
