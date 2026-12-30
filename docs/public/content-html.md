# 본문 HTML 계약

blogd가 주는 글 본문(`content_html`)은 **스타일이 없는 의미 HTML**이다. 각 블로그가 자기 디자인으로 칠한다.
아래 훅은 `/v1` 안에서 바뀌지 않는다. 훅을 추가할 수는 있고, 없애거나 의미를 바꾸려면 새 API 버전이 필요하다.

> 상태: 초안. v0.2.0 렌더러 구현과 함께 확정한다.

| 요소        | 형태                                                               | 비고                                                                                       |
| ----------- | ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------ |
| 제목        | `<h2 id="...">` ~ `<h6 id="...">`                                  | `id`는 글 안에서 유일. 목차 JSON의 `id`와 같다. `h1`은 본문에 없다(글 제목은 web이 그린다) |
| 코드 블록   | `<pre data-lang="go" data-filename="main.go"><code>…</code></pre>` | 토큰은 chroma의 짧은 클래스(`k` 키워드, `s` 문자열, `m` 숫자, `nf` 함수, `c` 주석 …)       |
| 인라인 코드 | `<code>`                                                           |                                                                                            |
| 콜아웃      | `<aside data-callout="note\|tip\|warning\|danger">`                | 첫 문단이 제목일 수 있다                                                                   |
| 이미지      | `<img src alt width height loading="lazy" decoding="async">`       | 항상 크기가 있다. 캡션이 있으면 `<figure>` + `<figcaption>`                                |
| 표          | `<table>` + `<thead>`/`<tbody>`                                    | 정렬은 `data-align`                                                                        |
| 각주        | `<sup><a href="#fn-1" id="fnref-1">`, `<section data-footnotes>`   |                                                                                            |

없는 것: 인라인 `style`, 디자인 시스템 클래스, `<script>`, 이벤트 속성.
함께 주는 값: `content_md`(원문), `toc`(제목 트리 JSON), `reading_minutes`.
