# BlueNyang's Dev-log

[blog.bluenyang.kr](https://blog.bluenyang.kr)의 새 구현입니다. 여러 블로그가 함께 쓰는 콘텐츠 API 서버 **blogd**와 BlueNyang 블로그의 화면 **web**이 들어 있는 모노레포입니다.

지금 운영 중인 사이트는 이전 구현(Nuxt + Directus)입니다. 진행 순서는 [ROADMAP.md](ROADMAP.md)에 있습니다.

## 구성

| 경로          | 기술                                               | 역할                                                                      |
| ------------- | -------------------------------------------------- | ------------------------------------------------------------------------- |
| `apps/server` | Go, PostgreSQL, S3(MinIO)                          | blogd. 여러 블로그의 콘텐츠 저장, 저장 시 렌더링, 읽기/관리 API, LLM 요약 |
| `apps/web`    | Astro, Cloudflare Workers, bluenyang 디자인 시스템 | BlueNyang 블로그 화면                                                     |
| `packages/`   | TypeScript                                         | 다른 블로그가 blogd를 쓰기 위한 adapter                                   |
| `docker/`     | Docker Compose                                     | 로컬 의존 서비스, 스테이징과 운영 배포                                    |

```
blog.bluenyang.kr     ─▶ web (Cloudflare, 미리 만든 페이지)
blogapi.bluenyang.kr  ─▶ blogd ◀─ croffle-dashboard(편집기), 팀 블로그
                          └─ 글이 바뀌면 사이트를 다시 만들어 web에 배포
```

공개 블로그에는 로그인이 없습니다. 글은 croffle-dashboard가 blogd 관리 API로 씁니다.

## 문서

| 문서                                         | 내용                                      |
| -------------------------------------------- | ----------------------------------------- |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 구성, API, 데이터 모델, 환경, 이전        |
| [docs/INSTALLATION.md](docs/INSTALLATION.md) | 설치, 로컬 실행, 스테이징, 환경변수       |
| [docs/DECISIONS.md](docs/DECISIONS.md)       | 정한 것과 이유                            |
| [docs/design/](docs/design/)                 | 디자인 시스템 연결, UI 시안               |
| [docs/model/](docs/model/)                   | SysML v2 시스템 모델                      |
| [docs/public/](docs/public/)                 | blogd를 쓰는 다른 블로그를 위한 공개 문서 |
| [CONTRIBUTING.md](CONTRIBUTING.md)           | 작업 절차, 브랜치, 커밋, PR               |
| [AGENTS.md](AGENTS.md)                       | 에이전트와 사람이 함께 따르는 작업 규칙   |

## 빠른 시작

```bash
corepack enable
pnpm install
docker compose -f docker/compose.yaml -f docker/compose.dev.yaml up -d postgres s3
```

자세한 내용은 [docs/INSTALLATION.md](docs/INSTALLATION.md).

## 라이선스

코드는 [MIT](LICENSE). 블로그 글의 라이선스는 각 글에 표시된 조건을 따릅니다.
