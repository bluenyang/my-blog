# 본문 HTML 계약

blogd가 주는 글 본문(`content_html`)은 **스타일이 없는 의미 HTML**이다. 각 블로그가 자기 디자인으로 칠한다.
아래 훅은 `/v1` 안에서 바뀌지 않는다. 훅을 추가할 수는 있고, 없애거나 의미를 바꾸려면 새 API 버전이 필요하다.

| 요소        | HTML 예시                                                                                                    | 규칙                                                                                            |
| ----------- | ------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------- |
| 제목        | `<h2 id="첫-걸음">첫 걸음</h2>`                                                                              | `h2`부터 `h6`까지 쓴다. 글 제목은 web이 그리므로 본문의 `h1`만 `h2`로 낮춘다.                   |
| 코드 블록   | `<pre data-lang="go" data-filename="main.go"><code>…</code></pre>`                                           | 언어나 파일 이름을 쓰지 않으면 해당 속성이 없다.                                                |
| 코드 토큰   | `<span class="k">return</span>`                                                                              | 코드 블록 안에서만 Chroma의 짧은 클래스(`k`, `s`, `m`, `nf`, `c` 등)를 쓴다.                    |
| 인라인 코드 | `<code>값</code>`                                                                                            | 언어와 토큰 클래스가 없다.                                                                      |
| 콜아웃      | `<aside data-callout="note"><p>참고할 점</p></aside>`                                                        | `note`, `tip`, `important`, `warning`, `caution` 중 하나다.                                     |
| 이미지      | `<img src="/a.jpg" alt="달" width="320" height="240" loading="lazy" decoding="async" srcset="/a.webp 320w">` | 크기와 `alt`는 항상 있다. 대체 글이 없으면 `alt=""`로 두고 변형본이 없으면 `srcset`을 생략한다. |
| 이미지 설명 | `<figure><img …><figcaption>보름달</figcaption></figure>`                                                    | 문단에 주소를 확인한 이미지 하나만 있으면 `p`를 생략한다. 이미지 제목이 있으면 설명으로 쓴다.   |
| 이미지 묶음 | `<div data-image-group="2">…</div>`                                                                          | 값은 열 수다. 1~4를 쓰며 기본값은 2다.                                                          |
| 표          | `<th data-align="center">이름</th>`, `<td data-align="right">1</td>`                                         | GFM 표에서 정렬을 지정한 칸에만 `left`, `center`, `right`를 쓴다.                               |
| 순서 목록   | `<ol start="3"><li>세 번째</li></ol>`                                                                        | 시작 번호가 1이 아닐 때만 `start`를 쓴다.                                                       |
| 할 일       | `<input checked="" disabled="" type="checkbox">`                                                             | 읽기 전용이다. 미완료 항목에는 `checked`가 없다.                                                |
| 각주 참조   | `<sup><a href="#fn-1" id="fnref-1">1</a></sup>`                                                              | 링크 안의 각주는 링크 바로 뒤에 둔다. 같은 각주를 다시 참조하면 `fnref-1-2`처럼 번호를 붙인다.  |
| 각주 목록   | `<section data-footnotes=""><ol><li id="fn-1">…<a href="#fnref-1">↩</a></li></ol></section>`                 | 글 끝에 두고 참조 위치마다 돌아가는 링크를 둔다.                                                |

## 작성 규칙

- 제목의 `id`는 소문자로 바꾸고 한글 등 문자와 숫자를 남긴다. 공백은 `-`로 합치고 문장 부호는 뺀다. 남은 글자가 없으면 `section`을 쓴다. 다른 제목이나 각주와 겹치면 `-2`, `-3` 순으로 붙인다.
- 코드 펜스 뒤에 `go [main.go]`처럼 쓴다. `data-lang`에는 작성한 이름을 소문자로 남기며 문자, 숫자, `+`, `#`, `-`, `.`만 허용한다. `plsql`은 SQL, `jsp`는 HTML로 강조한다. `conf`와 모르는 언어는 강조하지 않는다.
- 인용문 첫 줄에 `> [!NOTE]`처럼 종류만 적는다. 대소문자는 구분하지 않는다. 그 밖의 인용문은 `blockquote`로 남긴다.
- 취소선은 `~~`로만 쓴다. `10~20`처럼 물결표 하나는 글자로 남긴다.
- `img`의 `width`, `height`는 화면에 보일 크기다. 비율은 파일과 같지만, 큰 이미지는 `src`의 파일이 이보다 작을 수 있다. 본문 너비를 넘지 않게 `max-width: 100%; height: auto`를 준다.
- 이미지 주소를 공개 주소와 크기로 바꿀 수 없으면 문단 안에 대체 글만 남긴다. HTML로 직접 쓴 `img`는 제거한다.
- 이미지 묶음은 아래처럼 쓴다. 닫는 줄이 없거나 알 수 없는 이름이면 표기를 글자로 남긴다.

```md
::prose-img-grid{columns="2"}
![아침](/morning.jpg)

![저녁](/evening.jpg)
::
```

마크다운 원문은 256KiB, 만든 HTML은 16MiB, 마크다운 표의 칸은 글 하나에 모두 2만 개까지다. 넘으면 글을 저장하지 않고 오류를 낸다.

## 링크와 직접 쓴 HTML

링크는 `http`, `https`, `mailto`, 상대 주소와 `#fragment`를 허용한다. `target`과 `rel`은 web이 정한다.

직접 쓴 HTML에서는 `table`, `thead`, `tbody`, `tr`, `th`, `td`, `sub`, `sup`, `ins`, `del`, `u`, `a`, `code`, `hr`, `br`, `kbd`, `mark`, `details`, `summary`만 남긴다.
속성은 `th`와 `td`의 `colspan`, `rowspan`, `a`의 `href`만 허용한다.
`script`, `style`, `iframe`, `title`, `textarea`, `xmp`, `noembed`, `noframes`, `noscript`, `plaintext`는 같은 인라인 요소나 HTML 블록 안에서 닫히면 내용까지 제거한다. 닫히지 않으면 태그만 제거한다.
본문에는 인라인 `style`, 디자인 시스템 클래스, 이벤트 속성이 없다.

## 함께 주는 값

- `content_md`는 마크다운 원문이다.
- `toc`는 문서 순서대로 제목의 앵커(HTML `id`와 같은 값), 서식 없는 제목, 단계(2~6)를 담은 평면 목록이다.
- `reading_minutes`는 한글 500음절과 라틴 문자 200단어를 각각 1분으로 계산해 더한다. 코드 블록은 절반만 반영하고 합계를 올림한다. 최소 1분이다.
