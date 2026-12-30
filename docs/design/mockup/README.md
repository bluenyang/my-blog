# 블로그 UI 시안 (bluenyang, compact)

`bluenyang-blog-compact.html` 한 파일이 새 블로그 UI의 기준 시안이다. 브라우저로 바로 열면 된다.
폰트(woff2)와 이미지가 base64로 들어 있어 4MB이고, 외부 요청이 없다.

| 항목          | 값                                                                 |
| ------------- | ------------------------------------------------------------------ |
| 받은 날       | 2026-12-30                                                         |
| sha256        | `9ad88e631bfb023eee855b95f9c53830a3e75f3b348b771357b9800edd92573e` |
| 디자인 시스템 | `~/ww/design-system/src/bluenyang` (커밋 `430b24d`, 2026-12-30)    |
| 생성          | Hallmark, redesign: restyle, genre: editorial, v2.0.0              |

> 시안 속 글, 시리즈, 라이선스는 전부 예시다. 문구 톤(해요체/합니다체)은 참고하되 내용은 옮기지 않는다.

## 시안이 기준인 것, 아닌 것

- **기준이다**: 레이아웃, 화면 구성, 컴포넌트 선택(`bn-*`), 간격과 타입 스케일, 문구 규칙.
- **기준이 아니다**: 라우팅. 시안은 해시 라우팅(`#post/12`) SPA로 짜여 있지만 시연용일 뿐이다.
  실제 사이트는 글마다 HTML이 따로 있는 경로(`/posts/12-slug`)를 쓴다. [`docs/architecture.md`](../../architecture.md) 참고.
- **토큰과 CSS는 시안에서 복사하지 않는다.** 시안에는 `tokens.css`와 `components.css`가 인라인으로 들어 있지만,
  구현에서는 디자인 시스템 저장소의 `pnpm ds export bluenyang --to <product>/src/design`으로 받는다.

## 화면 목록

시안 안의 `<template id="template-*">`와 해시 경로로 확인한 화면이다.

| 시안 경로                 | 실제 경로(안)                | 화면                                                                                                                   | 주요 부품                                        |
| ------------------------- | ---------------------------- | ---------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| `#home`                   | `/`                          | 타이핑 히어로(여러 언어 Hello World), 최신 글 6개, 시리즈 카드                                                         | Header(blog), List, Card, Badge                  |
| `#posts`                  | `/posts?page=n`              | 전체 글 목록                                                                                                           | List, Pagination                                 |
| `#post/{n}`               | `/posts/{n}-{slug}`          | 글 상세: 카테고리, 시리즈(n편), 작성자, 날짜, 읽는 시간, CCL, 태그, 목차, 시리즈 묶음, 본문, 이전/다음 글, 작성자 카드 | Prose, CodeBlock, TableOfContents, Table, Avatar |
| `#series` · `#series/{i}` | `/series` · `/series/{slug}` | 시리즈 목록과 시리즈별 글                                                                                              | Card, List                                       |
| `#tags` · `#tag/{name}`   | `/tags` · `/tags/{slug}`     | 태그 칩과 태그별 글                                                                                                    | Chip                                             |
| `#category/{name}`        | `/categories/{slug}`         | 카테고리별 글                                                                                                          | List                                             |
| `#search/...`             | `/search?q=`                 | Ctrl K 검색 팔레트, 전체 결과 페이지                                                                                   | Dialog(modal), SearchField                       |
| `#license`                | `/license`                   | CC BY 4.0 안내                                                                                                         | Card, Alert                                      |
| 그 밖                     | 404                          | 찾을 수 없음                                                                                                           | EmptyState                                       |

공통 골격: 왼쪽 Drawer(`bn-drawer--blog`, 288px; 카테고리 트리, 시리즈, 태그, 링크), 떠 있는 Header,
블로그 Footer(카테고리, 페이지 열), 테마 토글.

## 시안에서 눈여겨볼 동작

- 목차는 "헤더 아래 112px 기준선을 마지막으로 지난 제목"을 고른다. 끝까지 스크롤했으면 마지막 항목. (`data-bn-spy`)
- 목차는 1024px 미만에서 본문 위로 접히고, 이상에서 오른쪽 208px 열에 붙는다.
- 코드 블록: 파일 이름 머리, 복사 버튼, 구문 색은 `syntax-*` 토큰.
- 제목마다 "링크 복사" 앵커.
- 히어로 타이핑은 일시 정지 버튼이 있고, 동작 줄이기 설정에서는 멈춘다.
- Footer의 기술 표기는 시안에서 "Made with Nuxt.js and Directus"다. 구현에서는 "Made with Astro and Go" 등 실제 스택으로 바꾼다.

## 텍스트만 빠르게 보기

base64를 걷어낸 사본을 만들면 300KB 정도로 줄어 읽기 쉽다.

```bash
perl -pe 's/base64,[A-Za-z0-9+\/=]{200,}/base64,…/g' bluenyang-blog-compact.html > /tmp/mock-stripped.html
```
