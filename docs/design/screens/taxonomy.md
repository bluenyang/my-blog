# 카테고리, 태그, 시리즈

글 목록 부분은 [posts.md](posts.md)와 같고, 여기에는 다른 점만 적는다. 없는 slug와 글이 없는 분류는 404다.

## 카테고리

- 주소 `/categories/{slug}`, 시안 `#category/{이름}`
- 데이터: `PublicCategory.name`, `PublicCategory.slug`, `PublicCategory.parentSlug`, `PublicCategory.postCount`
- 제목은 카테고리 이름, 아래에 "카테고리".
- 상위 카테고리는 하위 카테고리의 글까지 모두 보인다. 글 수도 그렇게 센다.
- 카테고리 목록 화면은 없다. 메뉴와 Footer에서 들어온다.

## 태그 목록

- 주소 `/tags`, 시안 `#tags`. 부품: Chip(`bn-chip--lg`)
- 데이터: `PublicTag.name`, `PublicTag.slug`, `PublicTag.postCount`
- 글이 많은 순, 같으면 이름순으로 모두 보인다(실제 198개, Q3). 글이 없는 태그는 만들지 않는다.
- 태그가 없으면 "아직 태그가 없어요."

## 태그

- 주소 `/tags/{slug}`, 시안 `#tag/{이름}`
- 제목은 `#{이름}`, 아래에 "태그". 390px에서 긴 이름은 줄을 바꾼다.

## 시리즈 목록

- 주소 `/series`, 시안 `#series`. 부품: Card
- 데이터: `PublicSeries.name`, `PublicSeries.slug`, `PublicSeries.description`, `PublicSeries.icon`, `PublicSeries.postCount`
- 640px부터 2열. 카드에 아이콘, 글 수, 이름, 설명. 설명이 없으면 비운다(실제 1개).
- 시리즈가 없으면 "아직 시리즈가 없어요."

## 시리즈

- 주소 `/series/{slug}`, 시안 `#series/{i}`
- 데이터: 위의 것과 `PostSummary.seriesPosition`
- 제목은 시리즈 이름, 아래에 설명.
- **첫 편부터** `seriesPosition` 순서로 보인다. 다른 목록과 반대다. 줄마다 있던 시리즈 이름은 뺀다.

## SEO

| 화면        | 제목      | 설명                                           | JSON-LD                            |
| ----------- | --------- | ---------------------------------------------- | ---------------------------------- |
| 카테고리    | `{이름}`  | `{이름} 카테고리의 글 {n}편`                   | `CollectionPage`, `BreadcrumbList` |
| 태그 목록   | `태그`    | 블로그의 태그 모음                             | `CollectionPage`                   |
| 태그        | `#{이름}` | `#{이름} 태그가 붙은 글 {n}편`                 | `CollectionPage`, `BreadcrumbList` |
| 시리즈 목록 | `시리즈`  | 주제별로 묶인 연재 글                          | `CollectionPage`                   |
| 시리즈      | `{이름}`  | 시리즈 설명, 없으면 `{이름} 시리즈의 글 {n}편` | `CollectionPage`, `BreadcrumbList` |

색인 여부는 [README](README.md)의 주소 표를 따른다. JS가 없어도 같다.
