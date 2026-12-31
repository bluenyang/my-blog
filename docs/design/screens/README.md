# 화면 명세

v0.3.0에서 만들 BlueNyang web의 화면이다. 모양의 기준은 [시안](../mockup/)이고, 여기에는 시안만 봐서는 알 수 없는 것(데이터, 상태, 주소, SEO)을 적는다.

| 화면                                                    | 명세                       |
| ------------------------------------------------------- | -------------------------- |
| 공통 골격, 검색 팔레트                                  | [shell.md](shell.md)       |
| 홈                                                      | [home.md](home.md)         |
| 글 목록 (전체, 카테고리, 태그, 시리즈가 함께 쓰는 규칙) | [posts.md](posts.md)       |
| 글                                                      | [post.md](post.md)         |
| 카테고리, 태그, 시리즈                                  | [taxonomy.md](taxonomy.md) |
| 검색 결과                                               | [search.md](search.md)     |
| 라이선스                                                | [license.md](license.md)   |
| 404, 410                                                | [errors.md](errors.md)     |

## 모든 화면에 적용

- **데이터**는 빌드할 때 받은 `SiteSnapshot`에서만 온다. 데이터 이름은 [모델](../../model/)의 이름을 그대로 쓰고, `test/script/screens.mjs`가 모델에 있는지 확인한다.
- **화면 상태는 빌드 때 정해진다.** blogd가 응답하지 않으면 빌드가 실패하고 이전 사이트가 남으므로, 독자가 보는 "불러오는 중"이나 "서버 오류" 화면은 없다.
- **JS 없이** 글 읽기, 목록 이동, 목차 링크가 된다. JS가 있어야 되는 것은 화면마다 따로 적는다.
- **너비**는 390px과 1440px에서 확인하고 320px에서 깨지지 않아야 한다. 나뉘는 지점은 시안의 640, 768, 1024px을 쓴다.
- **날짜**는 `2026. 12. 28` 형식, 한국 시간. `<time datetime>`을 쓴다.
- **외부 링크**는 새 창으로 열고 `rel="noreferrer"`와 바깥 링크 아이콘을 붙인다.

## 모든 화면의 메타

| 항목       | 값                                                                                                                                   |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `<title>`  | `{화면 제목} \| BlueNyang`. 홈만 `BlueNyang's Dev-log`                                                                               |
| canonical  | 자기 주소(쿼리 없음). 한글 slug는 퍼센트 인코딩                                                                                      |
| OG         | `og:title`, `og:description`, `og:url`, `og:image`, `og:type`, `og:locale=ko_KR`, `og:site_name`, `twitter:card=summary_large_image` |
| `og:image` | 글에 대표 이미지가 있으면 그것, 없으면 기본 이미지                                                                                   |
| 피드       | `<link rel="alternate">`로 RSS와 JSON Feed                                                                                           |

## 주소

| 화면            | 주소                                                                 | 색인                    | sitemap | 기존 주소에서                                                                 |
| --------------- | -------------------------------------------------------------------- | ----------------------- | ------- | ----------------------------------------------------------------------------- |
| 홈              | `/`                                                                  | O                       | O       | 같다                                                                          |
| 전체 글         | `/posts`                                                             | O                       | O       | 같다                                                                          |
| 전체 글 2쪽부터 | `/posts/page/{n}`                                                    | noindex, follow         | X       | `/posts?page={n}`에서 JS로 옮긴다                                             |
| 글              | `/posts/{number}-{slug}`                                             | O                       | O       | 같다. slug가 틀리거나 없으면 301                                              |
| 글 원문         | `/posts/{number}-{slug}.md`                                          | noindex(`X-Robots-Tag`) | X       | 새로 생김                                                                     |
| 카테고리        | `/categories/{slug}`, `/categories/{slug}/page/{n}`                  | noindex, follow         | X       | 같다                                                                          |
| 태그 목록       | `/tags`                                                              | noindex, follow         | X       | 같다                                                                          |
| 태그            | `/tags/{slug}`, `/tags/{slug}/page/{n}`                              | noindex, follow         | X       | 같다                                                                          |
| 시리즈 목록     | `/series`                                                            | O                       | O       | 같다                                                                          |
| 시리즈          | `/series/{slug}`, `/series/{slug}/page/{n}`                          | noindex, follow         | X       | 같다                                                                          |
| 검색 결과       | `/search?q=`                                                         | noindex, follow         | X       | `?search=`도 받는다. `?category=`, `?tag=`, `?series=`는 해당 화면으로 옮긴다 |
| 라이선스        | `/license`                                                           | O                       | O       | 같다                                                                          |
| 없는 주소       | -                                                                    | 404                     | X       | 없는 카테고리와 태그는 지금 200인데 404로 바뀐다                              |
| 피드 등         | `/rss.xml`, `/feed.json`, `/sitemap.xml`, `/robots.txt`, `/llms.txt` | -                       | -       | `/feed.json`, `/llms.txt`는 새로 생김                                         |

색인 여부는 기존 사이트를 따른다. 분류 화면은 글 목록이 겹칠 뿐이라 색인하지 않되 링크는 따라가게 둔다.

## 피드와 원문

| 주소                     | 내용                                                                            | 데이터                                                                                                                |
| ------------------------ | ------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| `/rss.xml`, `/feed.json` | 최근 50편, 본문 전체. 본문 안의 주소는 절대 주소로 바꾼다. 이메일은 넣지 않는다 | `PostDetail.title`, `PostDetail.summary`, `PostDetail.contentHtml`, `PostDetail.publishedAt`, `PublicAuthor.nickname` |
| `/sitemap.xml`           | 위 표의 O만. 글의 `lastmod`는 `updatedAt`                                       | `PostSummary.number`, `PostSummary.slug`, `PostSummary.updatedAt`                                                     |
| `/posts/….md`            | 제목, 날짜, 원래 주소, 라이선스를 앞에 붙인 마크다운 원문                       | `PostDetail.contentMd`, `PublicLicense.code`                                                                          |
| `/llms.txt`              | 블로그 소개와 글 목록(제목, `.md` 주소, 요약)                                   | `PublicBlog.title`, `PublicBlog.description`, `PostSummary.summary`                                                   |

RSS의 글 식별자(`guid`)가 Directus의 것에서 글 주소로 바뀌므로, 구독 중인 리더에 최근 글이 한 번 새 글처럼 보일 수 있다.

## 확인이 필요한 것

시안과 실제 데이터 또는 디자인 시스템이 어긋나는 곳이다. 굵은 글씨가 지금 명세에 적은 기본값이다.

| #   | 무엇                                                                                   | 선택                                                                                                   |
| --- | -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| Q1  | 글 51편 중 48편에 대표 이미지가 있는데 시안은 어디에도 보여 주지 않는다                | **화면에는 쓰지 않고 공유 미리보기(OG)에만** / 글 상단이나 카드에 표시                                 |
| Q2  | 한 쪽의 글 수: 시안 5편, 지금 사이트 10편                                              | **10편** / 5편                                                                                         |
| Q3  | 글마다 태그가 4~9개이고 모두 198개다. 시안의 예시는 글마다 2~3개, 모두 18개            | **카드 2개, 목록 3개까지 보이고 나머지는 `+N`. 메뉴에는 글이 많은 10개, `/tags`에는 전부** / 다른 개수 |
| Q4  | Footer의 "Made with Nuxt.js and Directus"                                              | **"Made with Astro and Go"** / 다른 문구 / 뺌                                                          |
| Q5  | "새 글" 표시의 기준이 시안에 없다                                                      | **발행한 지 14일이 안 된 글** / 다른 기준 / 뺌                                                         |
| Q6  | 작성자 그림이 시안은 글자 "BN"이다. 디자인 시스템은 글쓴이에 프로필 그림을 쓰라고 한다 | **프로필 그림**, 없으면 "BN" / 항상 "BN"                                                               |
