# AGENTS.md

BlueNyang 블로그(`blog.bluenyang.kr`)와, 여러 블로그가 함께 쓰는 콘텐츠 API 서버 `blogd`를 담은 모노레포다.
이 문서에는 **잘 바뀌지 않는 것**만 적는다: 프로젝트의 경계, 작업 절차, 규칙, 검증 방법.
진행 상황은 적지 않는다. 버전 목표는 [ROADMAP.md](ROADMAP.md), 지금 상태는 `.loctx/status/`에 있다.

## 0. 먼저 읽을 것

1. `.loctx/status/` (있으면): 지금 무엇을 하고 있는지. 없으면 `script/init-loctx.sh`로 만든다.
2. [ROADMAP.md](ROADMAP.md): 지금 버전의 목표. 범위 밖의 일을 먼저 하지 않는다.
3. 진행 중인 버전의 `.agents/intent/`와 `.agents/spec/`: 승인된 목표와 계획.
4. [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): 구성 요소와 경계. 구조를 건드리기 전에 반드시.
5. [docs/DECISIONS.md](docs/DECISIONS.md): 이미 정한 것. 뒤집으려면 사용자에게 먼저 묻는다.
6. UI 작업이면 `apps/web/src/design/bluenyang/DESIGN.md`와 [docs/design/](docs/design/).

## 1. 저장소 구조

```
apps/server/        Go 서버 blogd. 콘텐츠 저장, 저장 시 렌더링, 읽기/관리 API, 작업자
  api/openapi.yaml  읽기 API 계약 (원본)
apps/web/           BlueNyang 블로그 (Astro, 미리 만들어 Cloudflare Workers에 배포)
packages/           다른 블로그가 blogd를 쓰기 위한 adapter (클라이언트, 프레임워크 연동)
docker/             compose.yaml(배포), compose.dev.yaml(로컬 덮어쓰기), compose.example.yaml(설치 예시)
docs/               ARCHITECTURE, INSTALLATION, DECISIONS, design/, model/(SysML v2), public/(외부 공개 문서)
script/             이 저장소의 스크립트 (버전 계산, 비밀값 검사, 리뷰 호출 등)
test/               저장소 수준 테스트: e2e, 시나리오, 스크립트 테스트, 고정 데이터
.agents/            intent, spec, handoff (커밋한다)
.loctx/             로컬 컨텍스트 (커밋하지 않는다)
```

- JS는 **pnpm** 워크스페이스(`apps/web`, `packages/*`)다. `npm`, `yarn` 명령을 쓰지 않는다.
- Go 모듈은 `apps/server/` 하나다. 모듈 경로는 `github.com/bluenyang/my-blog/apps/server`.
- 빌드 파일은 `Containerfile`이라 부른다(`Dockerfile` 아님). 빌드 컨텍스트는 저장소 루트다.
- 아직 없는 디렉터리는 그 일을 하는 버전에서 만든다. 빈 골격을 미리 만들지 않는다.

### 경계

- **blogd는 블로그 페이지를 그리지 않는다.** 특정 블로그의 디자인, 레이아웃, 문구가 blogd에 들어가면 경계를 어긴 것이다.
- **web은 읽기만 한다.** 로그인과 편집 기능을 넣지 않는다. 쓰기는 croffle-dashboard가 blogd 관리 API로 한다.
- **web과 adapter는 blogd 내부를 모른다.** `openapi.yaml`에 있는 것만 쓴다.
- **브라우저는 blogd를 직접 부르지 않는다.** web을 빌드할 때나 web의 서버 쪽에서 부른다.

## 2. 작업 절차

모든 작업은 버전 단위로 진행한다. 단계마다 산출물을 남기고, 승인이 필요한 곳에서는 멈춘다.

```
intent 작성 ─▶ [승인] ─▶ spec(plan 단위) 작성 ─▶ [승인] ─▶ 구현(작은 커밋) ─▶ 테스트 ─▶ 리뷰 ─▶ PR ─▶ [사람이 머지]
```

1. **intent**: 버전이 시작되면 `.agents/intent/vX.Y.Z.md`에 구현 목표, 범위 밖, 쓸 기술, 구현 방향, 위험, 완료 기준을 적는다.
   사용자에게 보여주고 **승인을 받기 전에는 spec을 쓰지 않는다.**
2. **spec**: 승인된 intent를 plan 단위로 나눠 `.agents/spec/vX.Y.Z/plan-NN-<slug>.md`에 적는다.
   plan 하나가 브랜치 하나, PR 하나다. 각 plan에 커밋 단위 작업 목록, 테스트, 리뷰 범위를 적는다.
   **승인을 받기 전에는 구현하지 않는다.**
3. **구현**: spec의 작업 목록을 따라 **작은 단위로 커밋한다.** 한 커밋은 한 가지 일만 하고, 그 커밋만으로 빌드가 깨지지 않는다.
4. **테스트와 리뷰**: 3절의 역할 분담을 따른다. 결과는 `.loctx/reports/`와 `.loctx/reviews/`에 남기고, 요약을 PR 본문에 적는다.
5. **handoff**: plan이나 세션이 끝나면 다음 작업자가 이어받을 수 있게 `.agents/handoff/`에 남긴다(무엇을 했고, 무엇이 남았고, 어디서 막혔는지).

승인 없이 진행해도 되는 것: 오탈자, 문서의 링크 수정, 승인된 spec 범위 안의 작은 보정. 그 밖의 범위 변경은 spec을 고치고 다시 승인받는다.

## 3. 에이전트 역할 분담

구현은 서브에이전트에 나눠 맡긴다. GPT와 Claude를 섞어 쓰되, 아래 역할은 정해진 쪽이 맡는다.

| 역할                         | 맡는 쪽                         | 방법                                                                                |
| ---------------------------- | ------------------------------- | ----------------------------------------------------------------------------------- |
| 구현                         | Claude 서브에이전트, GPT(codex) | plan의 작업 단위로 나눠 맡긴다. 같은 파일을 두 에이전트가 동시에 고치지 않게 나눈다 |
| 단위, 통합 테스트            | Claude 계열                     | 모델은 난이도에 따라 고른다                                                         |
| 코드 리뷰 1차                | GPT-6.3 Astra                   | `script/review.sh gpt-6.3-astra <base>`                                             |
| 코드 리뷰 2차                | GPT-6.2 Sol                     | 1차 지적을 반영한 뒤 `script/review.sh gpt-6.2-sol <base>`                          |
| 테스트 시나리오, 기능 테스트 | Gemini (`agy`)                  | `script/scenario.sh <scenario-file>`                                                |

- 리뷰와 시나리오 테스트는 headless로 호출한다(`codex exec`, `agy -p`). 결과 파일은 `.loctx/`에만 쓴다.
- 리뷰 지적은 반영하거나, 반영하지 않는 이유를 PR 본문에 적는다. 조용히 무시하지 않는다.
- 에이전트 사이의 요청, 응답, 중간 결과는 `.loctx/exchange/`에 파일로 주고받는다. 대화로만 넘기지 않는다.
- 서브에이전트에게는 intent와 spec 경로, 맡은 작업 단위, 건드려도 되는 파일 범위를 반드시 넘긴다.

## 4. Git과 PR

- **`master`에 직접 커밋하지 않는다.** 예외는 저장소의 첫 커밋과, 사용자가 그때그때 명시적으로 허락한 경우뿐이다.
- 항상 브랜치를 따서 작업하고 PR을 만든다. **머지는 사람이 한다.** 에이전트는 머지하지 않는다.
- 머지 방식은 **Rebase and merge**다. 그래서 브랜치의 커밋 하나하나가 그대로 `master`에 남는다. 커밋을 깔끔하게 유지한다.
- 서로 의존하는 브랜치 여러 개를 작업할 때는 `gh stack`으로 쌓는다. 앞 브랜치가 머지되면 `gh stack`으로 나머지를 다시 쌓는다.
- 브랜치 이름: `<type>/<version>-<slug>` (예: `feat/v0.2.0-renderer`, `docs/v0.1.0-sysml-model`).
- 사용자가 요청하지 않으면 push하지 않는다. PR 생성은 spec에 따라 plan이 끝났을 때 한다.

### 커밋 메시지

Conventional Commits. 제목은 소문자로 시작하고 명령형, 마침표 없음. 한 커밋 안에서 영어와 한국어를 섞지 않는다.

```
<type>(<scope>): <subject>
```

- type: `feat` `fix` `docs` `chore` `ci` `build` `refactor` `test` `perf` `style` `revert`
- scope: `server` `web` `api` `adapter` `docker` `ci` `docs` `agents` `script` `test` (server 안은 `server/render`처럼 좁혀도 된다)
- `commit-msg` 훅이 형식을 검사한다(`script/check-commit-msg.sh`).

## 5. 불변식

바꿔야 하면 코드보다 먼저 사용자와 상의한다.

### 5.1 API 계약

- `/v1`은 깨지 않는다. 필드 추가는 되고, 이름 변경, 삭제, 의미 변경은 `/v2`로.
- 계약을 바꿀 때는 `openapi.yaml` → server 구현 → adapter 재생성을 같은 PR에서 한다.
- `/v1`은 인증 없는 읽기 전용이다. 쓰기는 `/admin/v1`에만 있고 Dex 액세스 토큰(Bearer)으로 인증한다. 쿠키 세션은 쓰지 않는다.

### 5.2 테넌트

- 모든 블로그 테이블에 `blog_id`가 있고, **모든 쿼리가 `blog_id`로 거른다.** 예외 없음.
- 권한은 `memberships(blog_id, user_id, role)`로만 판단한다. 다른 블로그의 데이터에 닿는 경로가 없는지 테스트로 확인한다.

### 5.3 읽기 경로

- 마크다운 렌더링, 하이라이트, 목차, 읽는 시간, 검색 색인, 이미지 변형은 **저장/업로드 시점에** 한다.
- 공개 요청은 LLM, Cloudflare API, Directus 같은 외부 서비스를 부르지 않는다.
- 공개 엔드포인트 하나는 고정된 적은 수의 쿼리로 끝난다. N+1 금지.

### 5.4 쓰기와 후속 작업

- 글과 미디어를 바꾸는 모든 경로는 **같은 트랜잭션에서** `outbox`에 이벤트를 남긴다.
- 요약, 사이트 빌드 요청, IndexNow, 웹훅 전달은 작업자만 한다. 요청 처리 중에 직접 부르지 않는다.
- 작업은 여러 번 실행돼도 결과가 같아야 한다(재시도되기 때문이다).

### 5.5 본문 HTML

- `content_html`은 디자인과 무관한 의미 HTML이다. 인라인 스타일과 특정 디자인 시스템 클래스(`bn-*` 등)를 넣지 않는다.
- 훅은 [docs/public/content-html.md](docs/public/content-html.md)에 있는 것만 쓴다. 바꾸면 그 문서와 렌더러 골든 테스트를 같이 고친다.

### 5.6 SEO/AEO (web)

- 공개 페이지의 **첫 응답 HTML에 본문, 제목, 메타, JSON-LD가 다 있어야 한다.** 본문을 JS로 채우는 공개 페이지를 만들지 않는다. 예외는 `noindex`인 검색 결과 화면(`/search`) 하나다(DECISIONS D43). 404와 410은 본문이 없으므로 제목과 설명만 있으면 된다.
- 공개 URL `/posts/{number}-{slug}`는 바꾸지 않는다. 바뀌면 blogd의 `redirects`에 301을 남긴다.
- 페이지를 추가하면 canonical, OG, JSON-LD, sitemap 포함 여부, `noindex` 여부를 함께 정한다. 검색 결과 페이지와 스테이징은 `noindex`.

## 6. 코드 규칙

### 6.1 server (Go)

- 라우팅은 표준 `net/http`(`ServeMux` 패턴). DB는 `pgx` + `sqlc`, 마이그레이션은 `goose`. 다른 것을 들이려면 먼저 묻는다.
- 포맷과 린트는 `golangci-lint` v2 하나로 한다(`golangci-lint fmt`: gofumpt, goimports / `golangci-lint run`). 설정은 `apps/server/.golangci.yml`.
- `//nolint`는 기본 금지. 불가피하면 규칙 이름과 이유를 적고 사용자에게 먼저 묻는다.
- 에러는 감싸서 올리고(`fmt.Errorf("load post %d: %w", n, err)`), HTTP 경계에서 한 번만 상태 코드로 바꾼다.
- SQL을 문자열로 조립하지 않는다. sqlc 생성 쿼리나 파라미터 바인딩만 쓴다.
- `context.Context`는 첫 인자. 핸들러에서 받은 것을 끝까지 넘긴다.
- 패키지 이름은 짧은 소문자 한 단어, 파일 이름은 snake_case.
- 날짜는 UTC로 저장하고, 표시용 변환(KST)은 web에서 한다.
- 순수 로직(렌더러, slug, 읽는 시간)은 테이블 테스트. 렌더러는 입력 마크다운과 기대 HTML의 골든 파일로 테스트한다.
- DB가 필요한 테스트는 빌드 태그 `integration`을 붙이고 `docker/compose.dev.yaml`의 DB를 쓴다.

### 6.2 web (Astro)

- 페이지는 빌드할 때 만든다(prerender). 요청 때 처리하는 것은 파일이 없는 글 URL의 301, 404, 410뿐이다. 클라이언트 JS는 검색 팔레트처럼 꼭 필요한 곳의 아일랜드만.
- 린트와 포맷은 OXC(`oxlint`, `oxfmt`). ESLint, Prettier를 들이지 않는다. 린트 에러는 끄지 말고 고친다.
- 파일과 디렉터리 이름은 kebab-case. 프레임워크가 요구하는 이름(`[slug].astro` 등)은 예외.
- 스타일은 bluenyang 토큰과 `bn-*` 부품만 쓴다. 색 hex를 쓰지 않는다. 부품의 높이, 패딩, 반경, 굵기, 포커스 링을 페이지에서 고치지 않는다.
- 상호작용은 디자인 시스템의 `behaviors.js`와 `data-bn-*`로 붙인다.
- `apps/web/src/design/`은 생성물이다. `~/ww/design-system`에서 `pnpm ds export bluenyang --to apps/web/src/design`으로만 갱신한다.
- 문구는 DESIGN.md의 "Voice and content"를 따른다: 한국어 먼저, 도움말과 빈 상태는 해요체, 공지와 오류는 합니다체, 이모지 없음, 버튼은 동작 동사.
- 접근성: `<time datetime>`, 의미 있는 `alt`, 아이콘만 있는 버튼에는 이름, 320px 폭에서 깨지지 않을 것.

## 7. 로컬 실행과 검증

컨테이너 빌드는 오래 걸리므로, **확인과 테스트는 로컬 프로세스로 한다.** 의존 서비스(Postgres, S3)만 컨테이너로 띄운다.

```bash
docker compose -f docker/compose.yaml -f docker/compose.dev.yaml up -d postgres s3   # 의존 서비스만
(cd apps/server && go run ./cmd/blogd serve)                                       # server :8080
pnpm --filter ./apps/web dev                                                       # web (vite) :4321
```

전체를 컨테이너로 확인할 때만 `docker compose -f docker/compose.yaml -f docker/compose.dev.yaml up --build`.

작업을 끝냈다고 보고하기 전에 해당하는 검사를 **실제로 실행**하고 결과를 확인한다. 실패하면 실패했다고 그대로 보고한다.
무엇을 돌렸고 무엇을 건너뛰었는지 보고에 적는다.

```bash
pnpm lint && pnpm fmt:check                                    # JS/TS/JSON/MD/YAML
(cd apps/server && golangci-lint fmt --diff && golangci-lint run && go test ./...)
export BLOGD_TEST_DATABASE_URL='postgres://blogd:blogd@127.0.0.1:55432/blogd?sslmode=disable' # 없으면 DB 테스트를 건너뛴다. trufflehog:ignore
(cd apps/server && go test -tags=integration ./...)            # compose.dev의 postgres가 떠 있어야 한다
pnpm --filter ./apps/web check && pnpm --filter ./apps/web build
bash test/script/run.sh                                         # script/ 테스트
script/model.sh check && script/model.sh render --check          # docs/model을 바꿨을 때 (Docker 필요)
```

- 공개 페이지를 바꿨으면 `curl -s`로 받은 HTML에 본문과 JSON-LD가 들어 있는지 확인한다(JS 없이).
- 마이그레이션을 추가했으면 빈 DB에서 올리고 내리는 것까지 확인한다.

### 훅

`pnpm install`이 lefthook을 설치한다(`lefthook.yml`).

| 훅         | 하는 일                                                 |
| ---------- | ------------------------------------------------------- |
| pre-commit | 스테이징된 파일만: oxlint, oxfmt, golangci-lint fmt/run |
| commit-msg | Conventional Commits 형식 검사                          |
| pre-push   | trufflehog 비밀값 검사, Go 단위 테스트(`-short`)        |

- **e2e와 시나리오 테스트는 pre-commit에 절대 걸지 않는다.** 느린 검사는 pre-push나 CI로 보낸다.
- 훅을 `--no-verify`로 건너뛰지 않는다. 훅이 틀렸으면 훅을 고친다.

## 8. 배포

- 릴리스는 GitHub Actions의 `release` 워크플로를 **사람이 직접 실행**하거나, 지시를 받았을 때 `gh workflow run release.yml`로 시작한다.
  에이전트가 스스로 릴리스를 시작하지 않는다. 처음에는 `dryrun=true`로 돌려 결과를 확인한다.
- 릴리스는 버전 태그, GHCR 이미지(`ghcr.io/bluenyang/my-blog-server`, `-web`), 릴리스 초안을 만든다. 초안 공개는 사람이 한다.
- 스테이징은 홈랩에서 `docker/compose.yaml`로 띄운다. `<staging-host>:8910` 한 포트로 열리고 `10.73.0.0/16`에서만 접근된다.

## 9. 작업 시 주의

- 비밀값은 코드와 커밋에 넣지 않는다. 환경변수로 주입하고, 추가하면 `docker/.env.example`과 docs/INSTALLATION.md의 표를 같이 고친다.
- 의존성은 최소로. Go는 표준 라이브러리 우선, JS는 이미 있는 것을 먼저 찾는다.
- 생성물(sqlc 출력, adapter의 생성 코드, `apps/web/src/design/`, 빌드 결과)은 직접 고치지 않는다.
- lockfile(`pnpm-lock.yaml`, `go.sum`)은 손으로 고치지 않는다.
- 스택이나 규칙 자체를 바꾸는 변경(린트 설정, 툴체인, 5절 불변식, 이 문서)은 실행 전에 사용자에게 확인받는다.
- Directus에 쓰는 코드를 만들지 않는다. Directus는 `blogd import directus`의 읽기 원천일 뿐이다.
- 새로 정한 것은 [docs/DECISIONS.md](docs/DECISIONS.md)에 적는다. 진행 상황은 이 문서가 아니라 `.loctx/status/`에 적는다.
