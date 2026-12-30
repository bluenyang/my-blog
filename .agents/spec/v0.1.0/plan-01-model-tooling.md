# Spec v0.1.0 / plan 01: 모델 도구

상태: 완료 (2026-12-30, CI 확인은 PR에서)
intent: [v0.1.0](../../intent/v0.1.0.md)
브랜치: `build/v0.1.0-model-tooling` (스택: `docs/v0.1.0-intent` 위)

## 목적

`.sysml` 파일을 명령 하나로 검증하고 그림으로 만든다. 로컬과 CI가 같은 컨테이너를 쓴다.

## 시험해 본 것

임시 폴더에서 작은 모델로 확인했다. 이 결과를 그대로 구현한다.

- 커널 jar의 Java API(`SysMLInteractive`)로 파일, 줄, 심각도가 있는 오류와 0/1 종료 코드를 얻는다. 표준 라이브러리 로딩을 포함해 약 5초.
- 파일은 의존 순서대로 읽어야 한다. 뒤의 파일을 먼저 읽으면 참조 오류가 난다.
- 패키지 이름이 표준 라이브러리(`Requirements` 등)와 겹치면 참조가 깨진다.
- 그림은 graphviz가 있어야 한다. 요소 ID 링크를 지우면 여러 번 만들어도 결과가 같다.

## 변경 범위

- `script/model.sh`, `script/model/`(Containerfile, `Model.java`)
- `docs/model/order.txt`(읽는 순서), `docs/model/views.txt`(그릴 그림 목록)
- `test/script/`, `test/fixtures/model/`
- `.github/workflows/model.yml`(경로 조건은 워크플로 단위라 ci.yml과 나눈다), `docs/INSTALLATION.md`, `docs/model/README.md`, `AGENTS.md` 7절(명령 한 줄)

## 작업 단위 (커밋 단위)

- [x] `build(script): add sysml v2 model container and wrapper` 커널 0.64.0을 SHA-256으로 확인해 이미지에 넣는다
- [x] `feat(script): add model check and render commands` `check`, `render`, `render --check`(커밋된 그림이 최신인지)
- [x] `test(script): cover model check with valid and broken fixtures`
- [x] `ci: check sysml model and rendered diagrams` `docs/model/`이나 `script/model/`이 바뀐 때만, 이미지 레이어 캐시
- [x] `docs: describe model commands`

`script/model.sh check`는 `order.txt`에 없는 `.sysml`이 있으면 실패한다. 빠뜨린 파일이 조용히 넘어가지 않게 한다.

## 테스트

- 단위/통합 (Claude): 정상 모델은 0, 없는 타입 참조는 1과 파일:줄, `order.txt` 누락은 1, `render`를 두 번 돌려 diff 없음
- 시나리오/기능 (Gemini): 해당 없음 (사용자 화면이 없다)

## 리뷰

- 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol (`script/review.sh`)
- 특히 볼 곳: 내려받는 파일의 해시 확인, 오류가 성공으로 처리되는 경로, 컨테이너가 만든 파일의 소유자

## 완료 기준

- [x] 깨끗한 체크아웃에서 Docker만으로 `check`와 `render`가 된다
- [x] CI에서 정상 모델은 통과하고 깨진 모델은 실패한다
