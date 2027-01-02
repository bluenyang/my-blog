# Spec v0.2.0 / plan 05: snapshot API

상태: 구현 끝 (2027-01-02)
intent: [v0.2.0](../../intent/v0.2.0.md)
브랜치: `feat/v0.2.0-snapshot` (스택: plan 04 위)

## 목적

사이트를 만드는 데 필요한 전부를 한 번에 준다.

## 변경 범위

- `apps/server/api/openapi.yaml`, `internal/content/`, `internal/api/`, `internal/store/`(쿼리)
- `docs/public/api.md`, `docs/public/README.md`
- `apps/server/api/`(모델과 계약 비교. YAML을 읽어야 해서 `test/script/` 대신 Go 테스트로), `script/openapi.sh`, CI(openapi 검사)
- 리뷰에서 더한 것: `migrations/00002_content_epoch.sql`, 가져오기의 블로그 비교, 백업 복원 절차. DB를 다시 만들면 버전이 처음부터 늘어 예전 `ETag`와 겹치기 때문이다

## 규칙

- `GET /v1/blogs/{blog}/snapshot`. 모양은 모델의 `SiteSnapshot`이고 JSON 이름은 모델의 이름을 그대로 쓴다.
- 읽기 전용 트랜잭션(`repeatable read`) 하나에서 정해진 수의 쿼리로 읽는다.
- `published`이면서 `public`인 글만 준다. 글이 없는 분류도 주되 수는 0이다. web이 뺀다.
- 글 수, 이전/다음 글, 시리즈의 글은 여기서 계산한다. 상위 카테고리는 하위의 글까지 센다.
- `content_version`으로 `ETag`를 주고, 같으면 304로 답한다. 응답은 gzip으로 줄인다.
- 오류는 `application/problem+json`. 없는 블로그는 404.
- 요청 수 제한은 외부에 공개할 때 만든다. 지금은 홈랩 안에서만 쓴다.

## 작업 단위 (커밋 단위)

- [x] `feat(api): define snapshot contract`
- [x] `feat(server): query site snapshot`
- [x] `feat(server): serve site snapshot`
- [x] `test(server): keep internal data out of the snapshot`
- [x] `test(api): match openapi with the model`
- [x] `ci: validate openapi`
- [x] `docs: describe the read api`

## 테스트

- 단위/통합 (Claude): 응답이 계약에 맞는 것. 초안, `protected`, 지운 글, 다른 블로그의 글이 나오지 않는 것. 응답 전체에 내부 이름(`dexSubject`, `legacy` 등)과 저장소 키가 없는 것. 글이 늘어도 쿼리 수가 같은 것. 304
- 시나리오/기능 (Gemini): `test/scenarios/v0.2.0-snapshot.md`. 가져온 실제 데이터로 화면 명세의 데이터가 모두 채워지는지 확인

## 리뷰

- 구현: GPT(codex). 테스트는 Claude. 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 새는 데이터, 모델과 계약의 차이, 응답 크기

## 완료 기준

- [x] 51편의 snapshot이 1초 안에 나온다
- [x] 계약, 모델, 구현이 서로 맞는 것을 테스트가 확인한다
