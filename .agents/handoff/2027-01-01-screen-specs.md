# Handoff 2027-01-01: 화면 명세 (v0.1.0 / plan 03)

관련: [spec](../spec/v0.1.0/plan-03-screen-specs.md) / 브랜치 `docs/v0.1.0-screen-specs`

## 한 일

- `docs/design/screens/`: 화면 8개 묶음의 데이터, 배치, 상태, SEO와 기존 주소 대응
- 검색을 빌드할 때 만든 파일로 바꿨다(D43). 운영 web은 blogd를 부르지 않는다
- 화면이 필요로 해서 모델에 더한 것: 라이선스 설정, 글 수, 시리즈 순번, 검색 파일
- `test/script/screens.mjs`: 명세의 데이터 이름이 `SiteSnapshot`에 있는지 검사

## 남은 일

- 사용자의 화면 승인과 Q1~Q6의 답(docs/design/screens/README.md)
- 디자인 시스템: `behaviors.js`가 테마 버튼 이름을 영어로 바꾸는 문제. v0.3.0 전에 그 저장소에서 고친다
- v0.2.0 가져오기: 본문의 `h1` 2곳은 `h2`로 낮춘다. 라이선스 설정(지금 CC BY-NC 4.0)도 옮긴다
- v0.3.0 시나리오에 넣을 것: 메뉴를 열어 본문이 좁아질 때, 예전 `?page=` 주소, 태그나 시리즈 이름으로만 찾은 검색, JS 없이 받은 첫 HTML의 메타

## 막힌 곳, 주의할 점

- `script/scenario.sh`는 정상으로 돈다. 시나리오 하나에 6분쯤 걸린다
- 리뷰나 시나리오가 도는 동안 명세를 고치지 않는다. 같은 파일을 읽는다

## 다음 작업자가 먼저 볼 것

- ROADMAP v0.2.0. `.agents/intent/v0.2.0.md`를 쓰고 승인받는다
