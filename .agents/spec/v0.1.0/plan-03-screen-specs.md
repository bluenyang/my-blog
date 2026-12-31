# Spec v0.1.0 / plan 03: 화면 명세

상태: 승인됨 (2026-12-30), 구현 끝, 화면 승인 대기
intent: [v0.1.0](../../intent/v0.1.0.md)
브랜치: `docs/v0.1.0-screen-specs` (스택: plan 02 위)

## 목적

시안의 모든 화면을 데이터, 상태, SEO까지 적어 v0.3.0에서 바로 만들 수 있게 한다. 화면이 요구하는 데이터를 모델과 대조해 v0.2.0 API의 빠진 필드를 미리 찾는다.

## 변경 범위

- `docs/design/screens/*.md`, `docs/design/README.md`
- `docs/design/mockup/`(보충 시안이 필요할 때만, 새 파일로)
- 대조에서 빠진 것이 나오면 `docs/model/`
- D43(정적 검색), D44(쪽 주소): 시작할 때 사용자가 정한 것과 그에 따른 것. ARCHITECTURE, AGENTS.md 5.6, 구성도에 반영한다
- `test/script/screens.mjs`: 명세의 데이터 이름을 모델과 대조

## 작업 단위 (커밋 단위)

- [x] `docs(design): add screen spec template and shared shell` Header, Drawer, Footer, 테마, 검색 팔레트
- [x] `docs(design): specify home and post list screens`
- [x] `docs(design): specify post detail screen` 목차, 시리즈, 코드 블록, 이전/다음 글
- [x] `docs(design): specify category, tag and series screens`
- [x] `docs(design): specify search, license and error screens`
- [x] `docs(design): map existing urls to new screens`
- [x] `docs(design): trace screen data to the model`
- 필요 없었음: `docs(design): add mockup for missing states`

### URL 대응

기존 sitemap에는 `/`, `/posts`, `/license`, `/posts/*`(51개)가 있다. 여기에 sitemap에 없는 기존 경로도 포함한다:
`/categories/:slug`, `/tags`, `/tags/:slug`, `/series`, `/series/:slug`, `/search`, `/rss.xml`, `?page=`.

### 화면을 쓰며 정할 것

- 시안과 디자인 시스템이 다른 곳은 목록으로 모아 묻는다. 임의로 한쪽을 고르지 않는다.
- Footer의 "Made with Nuxt.js and Directus"를 대신할 문구

## 테스트

- 단위/통합 (Claude): 명세의 데이터 이름이 모두 모델에 있는지, 시안의 화면과 기존 경로가 빠짐없이 대응하는지 대조
- 시나리오/기능 (Gemini): 시안을 브라우저로 열어 명세와 다른 곳을 찾는다 (`test/scenarios/v0.1.0-mockup-vs-spec.md`)

## 리뷰

- 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 빠진 상태, SEO 조건의 누락, 모델에 없는 데이터

## 완료 기준

- [x] 시안의 모든 화면과 기존 경로에 명세가 있다
- [x] 화면이 쓰는 데이터가 모두 모델에 있다
- [ ] 사용자가 화면 명세를 승인했다
