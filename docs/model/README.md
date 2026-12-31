# 시스템 모델 (SysML v2)

SysML v2 텍스트 표기로 쓴 시스템 설계다. intent와 spec, 테스트는 여기의 이름으로 요구사항과 요소를 부른다.
모델과 [ARCHITECTURE.md](../ARCHITECTURE.md)가 다르면 모델이 맞다.

## 파일

| 파일                 | 패키지             | 내용                                                      |
| -------------------- | ------------------ | --------------------------------------------------------- |
| `requirements.sysml` | `BlogRequirements` | AGENTS.md 5절의 불변식                                    |
| `content.sysml`      | `BlogContent`      | 글, 카테고리, 시리즈, 미디어, outbox 이벤트와 관계의 개수 |
| `interfaces.sysml`   | `BlogInterfaces`   | 포트와 오가는 항목                                        |
| `blog-system.sysml`  | `BlogSystem`       | 구성 요소와 연결                                          |
| `satisfaction.sysml` | `BlogSatisfaction` | 어느 요소가 요구사항을 만족하는지                         |
| `behavior.sysml`     | `BlogBehavior`     | 읽기, 검색, 저장, 후속 작업, 가져오기의 흐름과 담당, 상태 |

## 그림

| 그림                                                                       |                                                                                                                                 |
| -------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| [구성과 연결](diagrams/system.svg)                                         | 환경마다 같은 부분. 운영(독자, 검색엔진 알림), 스테이징(gateway), 웹훅, Directus 이전은 아래와 `blog-system.sysml`에서 확장한다 |
| [운영](diagrams/production.svg) · [스테이징](diagrams/staging.svg)         | 공통 구성에 더해지는 부분만                                                                                                     |
| [요구사항과 맡는 요소](diagrams/satisfaction.svg)                          |                                                                                                                                 |
| [콘텐츠 구조](diagrams/content.svg)                                        |                                                                                                                                 |
| [글 저장](diagrams/save-post.svg)                                          |                                                                                                                                 |
| [글 상태](diagrams/post-states.svg) · [작업 상태](diagrams/job-states.svg) |                                                                                                                                 |

## 도구

OMG SysML v2 Pilot Implementation(2026-10)을 컨테이너로 묶어 쓴다. Docker만 있으면 된다. 처음 한 번은 이미지를 만드느라 몇 분 걸린다.

```bash
script/model.sh check            # 오류를 파일:줄:칸으로 보여 주고 실패한다
script/model.sh render           # diagrams/*.svg를 다시 만든다
script/model.sh render --check   # 커밋된 그림이 최신인지 확인한다 (CI)
```

| 파일        | 무엇                                                    |
| ----------- | ------------------------------------------------------- |
| `order.txt` | 읽는 순서. 폴더의 `.sysml`이 모두 있어야 한다           |
| `views.txt` | 그릴 그림. `<파일 이름> <보기 종류> <요소> [스타일...]` |
| `diagrams/` | 만들어진 그림. 직접 고치지 않고 모델과 함께 커밋한다    |

- 뒤의 파일은 앞의 파일만 참조할 수 있다.
- 패키지 이름은 `Blog`로 시작한다. `Requirements`처럼 표준 라이브러리와 겹치면 참조가 깨진다.
- 편집은 아무 편집기로나 한다. VS Code에는 SysML v2 확장이 있다.
- 그림 하나는 요소 1000개까지 그릴 수 있다. 넘으면 `render`가 실패하니 구성을 나눈다.
