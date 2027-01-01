# Spec v0.2.0 / plan 02: 스키마와 저장소

상태: 구현 끝 (2027-01-02)
intent: [v0.2.0](../../intent/v0.2.0.md)
브랜치: `feat/v0.2.0-schema` (스택: plan 01 위)

## 목적

콘텐츠를 담을 테이블을 만들고, 다른 블로그의 데이터가 섞일 수 없게 DB가 막는다.

## 변경 범위

- `apps/server/migrations/`, `apps/server/internal/store/`(sqlc 쿼리와 생성물), `apps/server/sqlc.yaml`
- `apps/server/cmd/blogd/`(`migrate up|down|status`), `/readyz`
- `script/sqlc.sh`, `.github/workflows/ci.yml`(Postgres를 띄우는 통합 테스트)

## 테이블

`blogs`, `users`, `categories`, `tags`, `series`, `posts`, `post_tags`, `navigations`, `media`, `post_tombstones`, `legacy_ids`

- 모양은 [모델](../../../docs/model/content.sysml)과 [ARCHITECTURE 2.6](../../../docs/ARCHITECTURE.md)을 따른다. 이번에 쓰지 않는 테이블과 열(작업, 회원, 수정 이력, 되살리기)은 만들지 않는다.
- 블로그에 속한 것끼리의 참조는 `(blog_id, id)` 복합 외래 키로 건다.
- `posts.visibility`는 `public`, `protected`(D45). `series_position`은 시리즈가 있을 때만 있고 시리즈 안에서 겹치지 않는다.
- 상태, 공개 범위처럼 정해진 값은 `CHECK`로 막는다.

## 작업 단위 (커밋 단위)

- [x] `feat(server): add content schema`
- [x] `feat(server): require the database url` 빠진 값은 이름을 모아 한 번에 알린다. 비밀값은 로그와 오류에 찍지 않는다
- [x] `feat(server): run migrations from the binary` goose를 라이브러리로 쓴다
- [x] `build(server): generate queries with sqlc` `script/sqlc.sh`가 고정된 버전의 컨테이너로 돌린다
- [x] `feat(server): report readiness` DB 연결과 마이그레이션 버전
- [x] `test(server): cover tenant isolation in the schema`
- [x] `ci: run integration tests with postgres` sqlc 결과가 최신인지도 확인

## 테스트

- 단위/통합 (Claude): 빈 DB에서 올리고 내리기. 다른 블로그의 카테고리, 시리즈, 태그, 이미지를 참조하면 거절되는 것. 값 제약마다 거절되는 예시. 비밀값이 로그와 오류에 나오지 않는 것
- 시나리오/기능 (Gemini): 해당 없음

## 리뷰

- 구현: Claude 서브에이전트. 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 모델과의 차이, `blog_id`가 빠진 쿼리, 되돌릴 수 없는 마이그레이션

## 완료 기준

- [x] 마이그레이션을 올리고 내리고 다시 올려도 된다
- [x] 블로그가 섞이는 참조를 DB가 모두 거절한다
