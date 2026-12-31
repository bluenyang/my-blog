# Spec v0.1.0 / plan 02: 시스템 모델

상태: 승인됨 (2026-12-30), 구현 끝, 모델 승인 대기
intent: [v0.1.0](../../intent/v0.1.0.md)
브랜치: `docs/v0.1.0-system-model` (스택: plan 01 위)

## 목적

ARCHITECTURE.md의 설계를 SysML v2로 옮기면서 빈 곳과 모순을 찾는다.

## 변경 범위

- `docs/model/*.sysml`, `docs/model/order.txt`, `docs/model/views.txt`, `docs/model/diagrams/*.svg`, `docs/model/README.md`
- `test/script/`, `test/fixtures/`(요구사항 연결 검사)
- D41, D42(web을 Cloudflare로, 홈랩 사이트 빌더): 구현 중에 사용자가 정한 배포 구조. 모델, ARCHITECTURE, AGENTS.md, ROADMAP, 구성도(`docs/diagrams/`)에 반영한다
- `script/model/Model.java`: 실제 모델을 그리며 드러난 문제만(배치 스타일, 한글, 요소 한도 초과를 실패로, 첫 오류에서 멈춤)
- 모델과 어긋난 곳에 한해 `docs/ARCHITECTURE.md`, `docs/DECISIONS.md`

## 작업 단위 (커밋 단위)

읽는 순서대로 쓴다. 패키지 이름은 `Blog`로 시작해 표준 라이브러리와 겹치지 않게 한다.

- [x] `docs(model): add requirements` `BlogRequirements`
- [x] `docs(model): add content structure` `BlogContent`: 엔티티, 관계의 개수, 블로그 소속
- [x] `docs(model): add interfaces` `BlogInterfaces`: `/v1`, `/admin/v1`, 사이트 빌드, S3, OIDC, Directus
- [x] `docs(model): add system composition` `BlogSystem`: 구성, 연결, `satisfy`
- [x] `docs(model): add behavior and states` `BlogBehavior`: 읽기, 검색, 발행, 가져오기, 글과 outbox 상태
- [x] `test(script): require every requirement to be satisfied`
- [x] `docs(model): add rendered diagrams` 구성 연결도, 데이터 구조, 요구사항 연결, 상태 2개
- [x] `docs: align architecture with the model`

### 요구사항 목록

| 이름                    | 출처 (AGENTS.md) | 만족하는 쪽  |
| ----------------------- | ---------------- | ------------ |
| `StableReadContract`    | 5.1              | blogd        |
| `PublicReadOnly`        | 5.1, 1절 경계    | blogd, web   |
| `BearerAdminAuth`       | 5.1              | blogd        |
| `TenantIsolation`       | 5.2              | blogd        |
| `RenderOnWrite`         | 5.3              | blogd        |
| `NoExternalCallsOnRead` | 5.3              | blogd        |
| `BoundedReadQueries`    | 5.3              | blogd        |
| `AtomicOutbox`          | 5.4              | blogd        |
| `IdempotentJobs`        | 5.4              | blogd        |
| `DesignNeutralHtml`     | 5.5              | blogd        |
| `HtmlFirst`             | 5.6              | web          |
| `StablePostUrl`         | 5.6              | blogd, web   |
| `IndexingPolicy`        | 5.6              | web, gateway |

### 모델이 답해야 할 질문

쓰면서 답이 정해지지 않은 것은 추측하지 않고 사용자에게 모아서 묻는다.
카테고리와 시리즈의 개수, 지운 글의 응답, 예약 발행, 발행 취소와 복구를 정했다(DECISIONS D34, D35, D37, D39, D40). 남은 질문은 없다.

## 테스트

- 단위/통합 (Claude): `script/model.sh check`, `render --check`, 모든 `requirement def`에 `satisfy`가 있는지 검사
- 시나리오/기능 (Gemini): 해당 없음

## 리뷰

- 1차 GPT-6.3 Astra, 2차 GPT-6.2 Sol
- 특히 볼 곳: AGENTS.md 5절 및 ARCHITECTURE.md와의 불일치, 문법은 맞지만 뜻이 틀린 관계

## 완료 기준

- [x] 검사가 모두 통과하고 그림이 읽을 만하다(눈으로 확인)
- [x] 위 요구사항이 모두 모델에 있고 연결돼 있다
- [x] 위 질문의 답이 DECISIONS.md에 있다
- [ ] 사용자가 모델을 승인했다
