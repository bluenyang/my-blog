# 읽기 API

사이트를 빌드할 때 서버에서 `GET /v1/blogs/{blog}/snapshot`을 한 번 호출한다. `{blog}`에는 블로그의 slug를 넣는다. 인증은 필요 없다.

```bash
curl --fail --compressed "$BLOGD_URL/v1/blogs/$BLOG_SLUG/snapshot" -o snapshot.json
```

## 응답으로 페이지 만들기

- `blogInfo`와 `navigation`으로 공통 메뉴를 만든다. 라이선스를 쓰는 블로그에만 `blogInfo.license`가 있다.
- `posts`는 공개 글 전체다. 최신 글이 먼저 오고 발행 시각이 같으면 번호가 큰 글이 먼저 온다. 시각은 UTC다.
- 글 페이지에는 [본문 HTML](content-html.md)인 `contentHtml`과 목차 `toc`를 쓴다. 원문은 `contentMd`에 있다.
- `previous`는 더 오래된 글, `next`는 더 최근 글이다. `seriesPosts`는 현재 글을 포함한 시리즈 전체를 첫 편부터 담는다. 세 필드 모두 본문이 없는 요약을 쓴다.
- `categories`, `tags`, `seriesList`에는 글이 없는 항목도 있다. 카테고리의 `postCount`에는 하위 카테고리 글도 들어간다.
- 글 번호가 `goneNumbers`에 있으면 410으로 답한다. 공개 글과 삭제 번호에 모두 없으면 404로 답한다.

목록은 비어 있어도 `[]`로 온다. 선택 필드는 값이 없으면 생략한다. `/v1`에 새 필드가 생길 수 있으므로 모르는 필드는 건너뛴다. 필드별 설명은 [OpenAPI 계약](../../apps/server/api/openapi.yaml)에 있다.

## 다시 빌드할 때

200 응답의 JSON과 `ETag`를 함께 저장한다. 다음 요청에 그 값을 그대로 `If-None-Match`로 보낸다. 304면 본문이 없으므로 저장한 JSON을 쓴다. `contentVersion`이 같아도 이미지 주소나 응답 구조가 달라질 수 있다.

블로그가 없으면 404, 서버에서 읽기에 실패하면 500이다. 오류 본문은 `application/problem+json`이며 `type`, `title`, `status`를 담는다. 오류가 나면 빌드를 중단하고 마지막에 배포한 사이트를 유지한다.
