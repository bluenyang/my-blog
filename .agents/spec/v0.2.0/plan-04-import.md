# Spec v0.2.0 / plan 04: Directus 가져오기

상태: 구현 끝 (2027-01-02)
intent: [v0.2.0](../../intent/v0.2.0.md)
브랜치: `feat/v0.2.0-import` (스택: plan 03 위)

## 목적

`blogd import directus --blog bluenyang` 한 번으로 글 51편과 이미지가 들어온다. 다시 돌리면 바뀐 것만 고친다.

## 변경 범위

- `apps/server/internal/directus/`(읽기만), `internal/media/`, `internal/importer/`, `cmd/blogd/`
- `test/fixtures/directus/`(가짜 글로 만든 응답. 실제 글은 저장소에 넣지 않는다)
- `script/compare-render.mjs`(지금 사이트와 비교), `docs/INSTALLATION.md`, `docker/.env.example`

## 규칙

- Directus에는 `GET`만 보낸다.
- `published`이면서 `public`인 글만 가져온다. 나머지는 수와 번호를 보고서에 적는다.
- 이미지 키는 `blogs/{blog_id}/{내용 해시}.{확장자}`. 이미 있으면 올리지 않는다. 변형본은 Directus의 변환 기능으로 받는다.
- 이미지를 모두 올린 뒤 DB를 트랜잭션 하나로 쓴다. 실패하면 DB는 그대로고, 남은 이미지는 다음에 다시 쓴다.
- 이미 가져온 것은 `legacy_ids`로 찾아 고친다. Directus에서 사라진 글은 지우지 않고 보고서에 적는다.
- 시리즈 순번은 발행한 순서로 매긴다. 상위 카테고리, 순서, 아이콘, 라이선스 설정을 옮긴다.
- 공개 내용이 바뀌었을 때만 `content_version`이 1 오른다.
- 시각은 Directus가 시간대 없이 준다. 지금 사이트가 보여 주는 날짜와 같아지는 해석을 확인해 UTC로 저장한다.

## 작업 단위 (커밋 단위)

- [x] `feat(server): read content from directus`
- [x] `feat(server): store media with variants`
- [x] `feat(server): import a blog in one transaction`
- [x] `feat(server): report import results` 사람이 읽는 표와 `--json`
- [x] `test(server): cover repeated and failed imports`
- [x] `test(script): compare rendered posts with the live site`
- [x] `docs: describe importing from directus`

리뷰와 테스트에서 나온 것은 `fix(server...)`, `fix(script)` 커밋으로 고쳤다. 정한 것은 DECISIONS D50~D52에 있다.

## 테스트

- 단위/통합 (Claude): 두 번 돌려 데이터가 같은 것. 글 수정, 시리즈 변경, 글 사라짐. 이미지 하나를 못 받을 때, DB 쓰기가 중간에 실패할 때. `protected`와 모르는 공개 범위가 들어오지 않는 것
- 실제 데이터: 로컬 DB로 51편을 가져와 제목, 코드, 표, 이미지, 링크 수와 날짜를 지금 사이트와 비교한다. 다른 글은 번호와 이유를 PR에 적는다
- 시나리오/기능 (Gemini): `test/scenarios/v0.2.0-import.md`. 가져온 HTML과 지금 사이트를 글 10편에서 눈으로 비교

## 리뷰

- 구현: Claude 서브에이전트. 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 다시 돌릴 때 생기는 중복, 날짜의 시간대, 받은 파일의 크기와 종류 확인

## 완료 기준

- [x] 빈 DB에서 글 51편, 카테고리, 태그 198개, 시리즈 2개가 들어오고 본문에 Directus 주소가 남지 않는다
- [x] 두 번째 실행의 보고서가 "바뀐 것 없음"이다
- [x] 지금 사이트와 다른 곳이 없거나 이유가 적혀 있다
