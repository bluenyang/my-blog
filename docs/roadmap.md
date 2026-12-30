# 로드맵

각 단계는 따로 배포할 수 있다. 끝난 항목은 `[x]`로 바꾸고 날짜를 적는다.
기존 Nuxt 사이트는 `master`에서 그대로 돌고, M3에서 도메인을 넘길 때까지 건드리지 않는다.

## M0. 하네스와 문서

- [x] `rewrite/monorepo` 브랜치에서 저장소 비우기 (2026-12-30)
- [x] AGENTS.md, README.md, 아키텍처, 결정 기록, 시안 정리 (2026-12-30)
- [ ] 루트 도구: pnpm 워크스페이스 설치, oxlint/oxfmt, lefthook 또는 husky, CI 골격
- [ ] Go 도구: Go 버전 고정, golangci-lint 설정, sqlc, goose
- [ ] `deploy/compose.yaml` 개발용 (Postgres, MinIO)

## M1. blogd 읽기

- [ ] 스키마와 마이그레이션
- [ ] 렌더러(goldmark + chroma + 목차 + 읽는 시간), 골든 파일 테스트
- [ ] 읽기 API `/v1` + `api/openapi.yaml`
- [ ] `blogd import directus --blog bluenyang` (글, 분류, 시리즈, 내비게이션, 파일 → MinIO)
- [ ] 피드 API (RSS/JSON Feed/sitemap 데이터)

## M2. web

- [ ] Astro 프로젝트, bluenyang export, 공통 골격(Header, Drawer, Footer, 테마)
- [ ] 홈, 글 목록, 글 상세(목차, 시리즈, 이전/다음), 카테고리, 태그, 시리즈, 검색, 라이선스, 404
- [ ] SEO/AEO 출력 (메타, JSON-LD, sitemap, RSS, `.md`, `llms.txt`)
- [ ] `packages/blog-client` (openapi.yaml에서 생성)

## M3. 배포와 전환

- [ ] 홈랩 Compose 배포(blogd, web), Traefik, Cloudflare
- [ ] 기존 sitemap URL 전수 200 확인, 화면 비교
- [ ] `blog.bluenyang.kr`을 Netlify에서 홈랩으로 전환. `master`에 병합

## M4. blogd 쓰기

- [ ] 관리 API `/admin/v1`, Dex 토큰 검증, `memberships` 권한
- [ ] 미디어 업로드(presigned PUT), 변형본 작업자
- [ ] outbox 작업자: 요약(LLM), purge, IndexNow, 웹훅
- [ ] slug 생성(한글 처리, Directus `post-slug-generator` 대체)

## M5. 팀 이전 (croffledev)

- [ ] 팀 블로그 개발 가이드와 클라이언트 배포
- [ ] 나머지 블로그 import, dashboard 데이터 계층과 로그인을 blogd로 교체
- [ ] Directus 종료, `legacy_ids` 정리

## M6. k8s

- [ ] 홈랩 정비와 함께 blogd, web을 k8s로
