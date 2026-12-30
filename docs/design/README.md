# 디자인

- 디자인 시스템: **bluenyang**. 원본은 `~/ww/design-system/src/bluenyang` (README.md가 브랜드 북, DESIGN.md가 규칙).
- 시안: [mockup/](mockup/). 레이아웃과 화면 구성의 기준이다.

## web으로 가져오기

디자인 시스템 저장소에서 export한다. 결과물은 생성물이라 이 저장소에서 고치지 않는다.

```bash
cd ~/ww/design-system
pnpm ds export bluenyang --to <이 저장소>/web/src/design
```

`web/src/design/bluenyang/`에 `DESIGN.md`, `styles/`, `fonts/`, `scripts/behaviors.js`, `assets/`, `components/*.md`가 생긴다.
부품이나 토큰이 모자라면 디자인 시스템 저장소에서 추가하고 다시 export한다.

## blogd 본문 HTML과의 연결

blogd의 `content_html`은 스타일이 없는 의미 HTML이다. web이 다음 훅을 bluenyang으로 칠한다.

| 훅                                                                   | web에서                               |
| -------------------------------------------------------------------- | ------------------------------------- |
| 본문 루트                                                            | `bn-prose` 안에 넣는다                |
| `pre > code` + chroma 토큰 클래스(`.k`, `.s`, `.m`, `.nf`, `.c` ...) | `bn-codeblock`, `syntax-*` 토큰       |
| `h2[id]`, `h3[id]` ...                                               | 제목 앵커(링크 복사), TableOfContents |
| `[data-callout="note"]` 등                                           | Alert 변형                            |
| `img[width][height]`                                                 | Media                                 |

훅 목록이 바뀌면 이 표와 blogd 렌더러 테스트를 같이 고친다.
