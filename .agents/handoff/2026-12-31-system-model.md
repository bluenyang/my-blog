# Handoff 2026-12-31: 시스템 모델 (v0.1.0 / plan 02)

관련: [spec](../spec/v0.1.0/plan-02-system-model.md) / 브랜치 `docs/v0.1.0-system-model`

## 한 일

- `docs/model/*.sysml` 6개와 그림. 요구사항 13개가 모두 맡는 요소에 이어져 있다
- 모델을 쓰며 ARCHITECTURE.md의 빈 곳을 고쳤다: 테이블마다 `blog_id`, 복합 외래 키, 공개 응답과 내부 데이터의 분리, outbox의 일(`trigger`)과 작업(`job`) 구분, 301/404/410
- `script/model/Model.java`: 배치 스타일, 한글 표시, 요소 한도 초과를 실패로, 첫 오류에서 멈춤

## 남은 일

- 사용자의 모델 승인
- v1.1.0 spec에 넣을 테스트: 되살리기와 완전 삭제의 경합, 되살렸다가 다시 지운 글, `restore_until` 직전과 직후, 작업자가 늦은 경우, 되돌린 글을 지웠다 되살리면 초안으로 돌아가는지, 예전 slug와 `.md` URL의 상태와 캐시
- v1.1.0에서 정할 것: 완전히 지운 글만 쓰던 이미지를 언제 지울지
- v0.3.0에서 고칠 것(D41, D42): `apps/web/Containerfile`, `docker/compose*.yaml`의 web, release 워크플로의 web 이미지. 지금은 이전 설계(SSR 컨테이너)다
- v0.3.0 spec에 넣을 테스트: 콘텐츠를 받은 직후 들어온 변경, 배포 응답이 유실된 재시도, IndexNow 중복, 홈랩을 끈 채 예전 slug와 `.md`의 200/301/404/410, 배포 실패 중에 내린 글
- plan 03: 화면 명세. 화면의 데이터는 `BlogInterfaces`의 `Public*`, `PostSummary`, `PostDetail`, `SiteResponse`와 대조한다

## 막힌 곳, 주의할 점

- `subject`, `event` 등은 SysML 예약어라 이름으로 쓸 수 없다
- 같은 개체인지는 `===`로 비교한다. `==`는 같은 시점의 부분까지 같아야 한다
- 그림은 JVM이 띄우는 스레드 수에 따라 달라질 수 있어 도구 이미지에서 고정해 두었다(`ActiveProcessorCount`, `SerialGC`). 이 옵션을 빼면 CI와 로컬의 그림이 어긋난다
- 그림 하나에 요소 1000개 한도가 있다. 넘으면 구성을 확장(`:>`)으로 나눈다

## 다음 작업자가 먼저 볼 것

- docs/model/README.md, [plan 03](../spec/v0.1.0/plan-03-screen-specs.md)
