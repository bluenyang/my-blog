# BlueNyang's Dev-log

https://blog.bluenyang.kr 의 새 구현. 함께 쓰는 콘텐츠 API 서버 `blogd`와 BlueNyang 블로그의 프런트엔드 `web`이 들어 있는 모노레포입니다.

> 상태: **M0 (설계와 하네스)**. 아직 코드가 없습니다. 지금 운영 중인 사이트는 `master` 브랜치의 Nuxt + Directus 구현입니다.

## 구성

| 구성 요소               | 기술                               | 역할                                                               |
| ----------------------- | ---------------------------------- | ------------------------------------------------------------------ |
| `blogd/`                | Go, PostgreSQL, MinIO              | 여러 블로그의 콘텐츠 저장, 저장 시 렌더링, 읽기/관리 API, LLM 요약 |
| `web/`                  | Astro SSR, bluenyang 디자인 시스템 | BlueNyang 블로그 화면                                              |
| `api/openapi.yaml`      | OpenAPI                            | 읽기 API 계약                                                      |
| `packages/blog-client/` | TypeScript                         | 계약에서 생성한 클라이언트, 팀 블로그용                            |

글 작성은 croffle-dashboard가 blogd의 관리 API로 합니다. 공개 블로그에는 로그인이 없습니다.

```
blog.bluenyang.kr     ─▶ web (Astro) ─▶ blogd
blogapi.bluenyang.kr  ─▶ blogd ◀─ croffle-dashboard, 팀 블로그
```

## 문서

| 문서                                         | 내용                                         |
| -------------------------------------------- | -------------------------------------------- |
| [docs/architecture.md](docs/architecture.md) | 구성, API, 데이터 모델, 배포, 이전           |
| [docs/decisions.md](docs/decisions.md)       | 정한 것과 이유                               |
| [docs/roadmap.md](docs/roadmap.md)           | 단계와 진행 상황                             |
| [docs/design/](docs/design/)                 | 디자인 시스템 연결, UI 시안                  |
| [AGENTS.md](AGENTS.md)                       | 작업 규칙과 검증 방법 (사람과 에이전트 공통) |

## 개발

M0이 끝나면 채웁니다. 필요한 것: Node 22 이상, pnpm(corepack), Go, Docker.
