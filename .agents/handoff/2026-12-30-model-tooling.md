# Handoff 2026-12-30: 모델 도구 (v0.1.0 / plan 01)

관련: [spec](../spec/v0.1.0/plan-01-model-tooling.md) / 브랜치 `build/v0.1.0-model-tooling`

## 한 일

- `script/model.sh check | render | render --check`와 도구 이미지(`script/model/`), `model.yml` CI, 테스트(`test/script/model.sh`)
- 스크립트의 실행 권한을 git에 기록했다. `core.filemode=false`인 환경에서는 `git add --chmod=+x`로 넣어야 한다
- 범위 밖 수정: `review.sh`와 `scenario.sh`가 표준 입력을 기다리며 시작하지 않던 문제

## 남은 일

- plan 02에서 `docs/model/*.sysml`을 쓰고 `order.txt`, `views.txt`를 채운다
- `script/scenario.sh`는 아직 실제로 돌려 보지 않았다 (plan 03에서 처음 쓴다)
- rootless Docker에서는 확인하지 못했다. 다른 UID로 그리는 것까지만 확인했다

## 막힌 곳, 주의할 점

- 패키지 이름이 표준 라이브러리와 겹치면(`Requirements` 등) 참조가 깨진다. `Blog`로 시작한다
- 도구 이미지의 apt 스냅샷이나 베이스 이미지를 바꾸면 그림이 달라질 수 있다. `render`를 다시 돌려 함께 커밋한다
- render 두 개를 동시에 돌리지 않는다

## 다음 작업자가 먼저 볼 것

- [plan 02](../spec/v0.1.0/plan-02-system-model.md), docs/model/README.md
