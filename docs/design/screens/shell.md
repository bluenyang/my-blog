# 공통 골격

시안: 모든 화면. 부품: Header(`bn-header--blog`), Drawer(`bn-drawer--blog`), Footer(`bn-footer--blog`), Dialog, SearchField, ThemeToggle, Chip, Divider, Avatar.

## 데이터

| 곳                | 데이터                                                                                                                           |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| 블로그 이름, 소개 | `PublicBlog.title`, `PublicBlog.description`                                                                                     |
| 메뉴의 카테고리   | `SiteResponse.categories`, `PublicCategory.name`, `PublicCategory.slug`, `PublicCategory.parentSlug`, `PublicCategory.postCount` |
| 메뉴의 시리즈     | `SiteResponse.seriesList`, `PublicSeries.name`, `PublicSeries.slug`, `PublicSeries.postCount`                                    |
| 메뉴의 태그       | `SiteResponse.tags`, `PublicTag.name`, `PublicTag.slug`, `PublicTag.postCount`                                                   |
| 메뉴의 링크       | `SiteResponse.navigation`, `PublicLink.label`, `PublicLink.url`, `PublicLink.icon`, `PublicLink.children`                        |
| 전체 글 수        | `SiteResponse.postCount`                                                                                                         |

소셜 링크(GitHub, Instagram, 홈페이지, RSS), 프로필 그림, Footer 문구는 이 블로그의 것이므로 web 코드에 둔다. blogd에 넣지 않는다.

## Header

- 왼쪽: 메뉴 버튼, 워드마크(홈으로). 오른쪽: 검색 버튼과 단축키 표시(`Ctrl K`, Mac은 `⌘ K`), 테마 전환.
- 640px 미만에서는 단축키 표시를 숨긴다. 360px 미만에서는 작은 Header를 쓴다.
- 글 화면에서만 아래쪽에 읽기 진행률이 보인다.

## 메뉴 (Drawer)

- 처음에는 닫혀 있다. 768px 미만에서는 화면을 덮고, 이상에서는 288px 폭으로 옆에 열려 본문을 민다.
- 순서: 블로그 소개, 소셜 링크, 검색 칸, 카테고리(맨 위에 전체 글), 시리즈, 태그, 링크.
- 하위 항목이 있는 카테고리는 이름(링크)과 펼침 버튼을 나눈다. 지금 화면이 하위 항목이면 펼친 채로 만든다.
- 지금 화면의 항목에 `aria-current="page"`.
- 태그는 글이 많은 순으로 10개(Q3). 뒤에 "전체 태그 보기"를 둔다.
- 하위 링크가 있으면 이름 옆에 펼침 버튼을 둔다. 주소가 있으면 이름도 링크이고, 없으면(예: GitHub 묶음) 이름만 보인다.
- 검색 칸은 `/search?q=`로 보내는 일반 폼이다.

## 검색 팔레트

- 열기: Header의 검색 버튼, `Ctrl K` / `⌘ K`.
- 처음 열 때 검색 파일을 한 번 받는다. 데이터는 `SearchEntry.title`, `SearchEntry.url`, `SearchEntry.kind`, `SearchEntry.summary`, `SearchEntry.keywords`.
- 두 글자부터, 입력을 멈추고 250ms 뒤에 찾는다. 한글을 조합하는 중에는 찾지 않는다. 대소문자는 구분하지 않는다.
- 제목, 요약, 찾기용 낱말(`keywords`)에서 찾는다. 결과는 파일에 담긴 순서(글 최신순, 태그, 시리즈)대로 최대 20개. 위아래 키로 고르고 Enter로 연다. 아래에 "전체 검색 결과 보기".

| 상태                                | 문구                                                                                 |
| ----------------------------------- | ------------------------------------------------------------------------------------ |
| 두 글자 미만                        | 두 글자 이상 입력해 주세요.                                                          |
| 찾는 중(검색 파일을 받는 동안 포함) | 검색 중…                                                                             |
| 결과 있음                           | 검색 결과 {n}개                                                                      |
| 결과 없음                           | 검색 결과가 없어요. 다른 단어로 검색해 보세요.                                       |
| 검색 파일을 못 받음                 | 검색을 준비하지 못했습니다. 네트워크를 확인하고 다시 시도해 주세요. (다시 시도 버튼) |

## Footer

- 프로필, 소셜 링크(GitHub, RSS, 이메일), 카테고리 열(최상위만), 페이지 열(홈페이지, 블로그, Docs, 태그, 시리즈, 라이선스).
- 이메일 주소는 배포 설정으로 받고, 없으면 버튼을 만들지 않는다.
- 맨 아래 저작권의 연도는 빌드한 해. 기술 표기는 Q4.

## 테마

- 처음에는 시스템 설정을 따르고, 누르면 그 선택을 기억한다(D36). 화면이 그려지기 전에 정해 깜박이지 않게 한다.

## JS가 없으면

메뉴, 검색 팔레트, 테마 전환 버튼은 동작하지 않으므로 숨긴다. 이동은 Footer의 링크로 한다. 테마는 시스템 설정을 따른다.
