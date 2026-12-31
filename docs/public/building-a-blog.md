# blogd 위에 블로그 만들기

> 상태: 초안. 읽기 API가 나오는 v0.2.0, adapter가 나오는 v1.2.0에서 채운다.

## 지켜야 할 것

1. **첫 응답 HTML에 본문이 있어야 한다.** SSR이나 정적 생성으로 그린다. 본문을 브라우저에서 불러오는 SPA는 검색엔진(특히 Naver)과 AI 답변 엔진이 읽지 못한다.
2. 글 URL은 `/posts/{number}-{slug}`를 권한다. blogd의 sitemap, 피드, 리다이렉트가 이 형태를 기준으로 만들어진다.
3. 페이지마다 canonical, OG, JSON-LD(`BlogPosting`, `BreadcrumbList`)를 넣는다. 필요한 값은 API가 준다.
4. 글이 바뀌면 blogd의 웹훅을 받아 페이지를 다시 만들거나 캐시를 비운다. 페이지를 미리 만들어 두면 blogd가 멈춰도 글이 열린다.
5. 본문 HTML은 [content-html.md](content-html.md)의 훅으로만 칠한다.

## 하지 않는 것

- 블로그 화면에서 로그인하거나 글을 쓰지 않는다. 쓰기는 편집기(croffle-dashboard)가 한다.
- 브라우저에서 blogd를 직접 부르지 않는다. 블로그 서버가 대신 부른다.
