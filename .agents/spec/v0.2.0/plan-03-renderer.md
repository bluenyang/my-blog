# Spec v0.2.0 / plan 03: 렌더러

상태: 구현 끝 (2027-01-02)
intent: [v0.2.0](../../intent/v0.2.0.md)
브랜치: `feat/v0.2.0-renderer` (스택: plan 02 위. 코드는 plan 02와 독립이라 나란히 만든다)

## 목적

마크다운을 [본문 HTML 계약](../../../docs/public/content-html.md)대로 바꾼다. DB나 네트워크를 쓰지 않는 순수 함수다.

## 시험해 본 것

- `goldmark` + GFM + `goldmark-cjk-friendly` v2로 51편을 0.1초에 변환했다. 처리되지 않은 `**`는 1곳이고 원문의 오타다(12번 글).
- chroma에 없는 언어 이름은 `plsql`, `jsp`, `conf` 셋이다. 차례로 SQL, HTML, 일반 글자로 그린다.

## 변경 범위

- `apps/server/internal/render/`, `testdata/`
- `docs/public/content-html.md`(이미지 묶음 훅 추가, "초안" 표시 떼기), `docs/design/README.md`

## 작업 단위 (커밋 단위)

- [x] `feat(server/render): convert markdown to semantic html` GFM, 한글 강조, `h1`을 `h2`로
- [x] `feat(server/render): highlight code blocks` 클래스만 붙인다. `data-lang`
- [x] `feat(server/render): assign heading ids and build toc` 한글 제목을 살린 `id`, 겹치면 번호
- [x] `feat(server/render): render callouts and image groups` `> [!NOTE]`, `::prose-img-grid`
- [x] `feat(server/render): sanitize embedded html` 허용 목록만
- [x] `feat(server/render): resolve images` 이미지 주소를 바꾸는 함수를 밖에서 받는다. 크기를 넣고, 모르는 이미지는 오류로 모은다
- [x] `feat(server/render): estimate reading time` 한글은 글자 수, 영문은 단어 수. 최소 1분
- [x] `docs: settle content html contract`

제목 `id`는 지금 사이트의 것과 다를 수 있다. 다르면 밖에서 걸어 둔 `#제목` 링크가 글의 맨 위로 가므로, 같은 규칙을 쓸 수 있는지 먼저 확인한다.

## 테스트

- 단위/통합 (Claude): 문법마다 골든 파일. 거르기는 `<script>`, `on*`, `javascript:`, `style`, `iframe`과 SVG 안의 스크립트. 무작위 입력(fuzz)에도 죽지 않는 것
- 51편 전체를 지금 사이트와 비교하는 것은 글이 DB에 들어오는 plan 04에서 한다

## 리뷰

- 구현: GPT(codex). 테스트는 Claude. 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: 거르는 순서(모두 그린 뒤에 거르는지), 계약에 없는 훅, 깨진 마크다운

## 완료 기준

- [x] 골든 테스트가 통과하고 계약 문서의 모든 훅에 예시가 있다
- [x] 허용하지 않은 태그와 속성이 결과에 없다
