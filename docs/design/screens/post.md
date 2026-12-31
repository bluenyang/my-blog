# 글

- 주소 `/posts/{number}-{slug}`, 시안 `#post/{n}`
- 부품: Prose, CodeBlock, TableOfContents, Chip, Badge, Avatar, Progress, Table, Alert, Media

## 데이터

| 곳          | 데이터                                                                                                                                                                                                                                                              |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 머리        | `PostDetail.category`, `PostDetail.series`, `PublicSeries.postCount`, `PostDetail.title`, `PublicAuthor.nickname`, `PublicAuthor.avatarUrl`, `PostDetail.publishedAt`, `PostDetail.updatedAt`, `PostDetail.readingMinutes`, `PublicLicense.code`, `PostDetail.tags` |
| 목차        | `PostDetail.toc` (`TocEntry.anchor`, `TocEntry.title`, `TocEntry.level`)                                                                                                                                                                                            |
| 시리즈 묶음 | `PostDetail.seriesPosts`, `PostDetail.seriesPosition`                                                                                                                                                                                                               |
| 본문        | `PostDetail.contentHtml`                                                                                                                                                                                                                                            |
| 끝          | `PostDetail.previous`, `PostDetail.next`, 글쓴이, `PublicLicense.code`                                                                                                                                                                                              |
| 메타        | `PostDetail.summary`, `PostDetail.cover`                                                                                                                                                                                                                            |

## 배치

- 본문 너비 680px. 1024px부터 목차가 오른쪽 208px 열에 붙고, 그 아래에서는 본문 위에 접혀 있다.
- 순서: 돌아가기, 카테고리와 시리즈, 제목, 글쓴이·날짜·읽는 시간·라이선스, 태그(모두), 시리즈 묶음, 본문, 이전/다음 글, 글쓴이 카드.
- 고친 날이 발행한 날과 다르면 날짜 옆에 "고침 2026. 10. 26"을 붙인다. 시안에는 없다.
- "이전으로 돌아가기"는 같은 사이트에서 왔으면 이전 화면의 읽던 자리로, 아니면 `/posts`로 간다.

## 목차

- 헤더 아래 112px 기준선을 마지막으로 지난 제목이 현재 항목이다. 아직 없으면 첫 항목, 직접 스크롤해 끝까지 내려왔으면 마지막 항목.
- 목차의 링크를 눌렀으면 누른 항목을 우선한다. 목차에 키보드 초점이 있어도 스크롤로 초점이 움직이지 않는다.
- 1024px 미만에서는 링크를 누르면 목차가 다시 접힌다.
- 제목이 없으면 목차를 만들지 않고 본문만 보인다.
- `h2`부터 `h5`까지 들여 쓴다. 본문의 `h1`은 blogd가 `h2`로 낮춘다(실제 2곳).

## 시리즈 묶음

- 바로 앞 글, 이 글, 바로 다음 글만 보이고 "전체 {n}편 보기"로 펼친다. 펼치면 버튼이 "접기"가 된다. 첫 글과 마지막 글에서는 두 편, 시리즈에 이 글뿐이면 한 편이 보인다.
- 순서는 `seriesPosition`을 따른다. 더 펼칠 글이 없으면 펼침 버튼이 없다. 30편짜리 시리즈가 실제로 있으므로 접힌 것이 기본이다.
- 현재 글은 링크가 아니고 "현재" 배지가 붙는다.

## 본문

- 훅을 칠하는 방법은 [디자인 README](../README.md)의 표를 따른다.
- 제목마다 링크 복사 버튼. 누르면 "링크 복사됨", 실패하면 "복사 실패".
- 인용문, 강조(`mark`), 목록, 각주는 Prose의 모양을 그대로 쓴다.
- 코드 블록: 종류 아이콘(터미널, 코드), 파일 이름(없으면 언어 이름), 복사 버튼. 긴 줄은 블록 안에서 가로로 스크롤한다.
- 표는 가로로 스크롤되는 틀에 넣는다. 이미지는 크기를 미리 잡아 글이 밀리지 않게 한다.

## 읽기 진행률

본문이 시작되는 곳부터 끝나는 곳까지를 0~100으로 Header 아래에 보인다.

## 상태

| 상태                          | 화면                                                                                                  |
| ----------------------------- | ----------------------------------------------------------------------------------------------------- |
| 시리즈가 아님                 | 시리즈 링크와 묶음을 만들지 않는다                                                                    |
| 태그가 없음(실제 1편)         | 태그 줄을 만들지 않는다                                                                               |
| 이전이나 다음 글이 없음       | 있는 쪽만. 첫 글과 마지막 글에서 생긴다                                                               |
| 본문이 아주 짧음(실제 109자)  | 읽는 시간은 "약 1분", 진행률은 처음부터 100                                                           |
| 라이선스 설정이 꺼짐          | 라이선스 표시와 JSON-LD의 `license`를 만들지 않는다                                                   |
| 요약이 아직 없음              | 화면은 같다(글에는 요약을 보이지 않는다). 설명과 OG는 README의 대체 규칙. 요약이 생기면 다시 빌드된다 |
| 이미지를 못 받음(홈랩이 꺼짐) | 자리는 그대로 두고 대체 글이 보인다                                                                   |
| slug가 다름, 지움, 없음       | [errors.md](errors.md)                                                                                |

## SEO

- 설명은 요약, `og:type=article`, `article:published_time`, `article:modified_time`.
- JSON-LD: `BlogPosting`(headline, description, image, datePublished, dateModified, author, articleSection, keywords, timeRequired, license, mainEntityOfPage)과 `BreadcrumbList`(홈, 전체 글, 카테고리, 글).
- `<link rel="alternate" type="text/markdown">`으로 `.md` 주소를 알린다.

## JS가 없으면

- 목차는 펼친 채로 보이고 링크로 이동한다. 현재 항목 표시와 진행률은 없다.
- 시리즈 묶음은 모두 펼쳐 보인다. 복사 버튼은 숨긴다. "돌아가기"는 `/posts`로 간다.
