# AGENTS.md

BlueNyang 블로그와, 여러 블로그가 함께 쓰는 콘텐츠 API 서버 `blogd`를 담은 모노레포다.
사람이 읽는 개요는 [README.md](README.md)에, 여기에는 **어떻게 작업하고 무엇으로 검증하는지**를 적는다.

## 0. 먼저 읽을 것

1. [docs/architecture.md](docs/architecture.md): 구성 요소와 경계. 구조를 건드리기 전에 반드시.
2. [docs/roadmap.md](docs/roadmap.md): 지금 어느 단계인지. 범위 밖의 일을 먼저 하지 않는다.
3. [docs/decisions.md](docs/decisions.md): 이미 정한 것. 다시 논의하려면 사용자에게 먼저 묻는다.
4. UI 작업이면 `web/src/design/bluenyang/DESIGN.md`와 [docs/design/mockup/](docs/design/mockup/).

## 1. 저장소 구조

```
api/openapi.yaml       읽기 API 계약 (원본)
blogd/                 Go 서버: 콘텐츠 저장, 저장 시 렌더링, 읽기/관리 API, 작업자
web/                   BlueNyang 블로그 (Astro SSR)
packages/blog-client/  openapi.yaml에서 생성한 TS 클라이언트. 팀 블로그에 배포한다
deploy/                compose.yaml, k8s/
docs/                  아키텍처, 결정 기록, 로드맵, 디자인
```

아직 없는 디렉터리는 [roadmap.md](docs/roadmap.md)의 해당 단계에서 만든다. 미리 빈 골격을 만들지 않는다.

- JS는 **pnpm** 워크스페이스(`web`, `packages/*`)다. `npm`, `yarn` 명령을 쓰지 않는다.
- Go 모듈은 `blogd/` 하나다(`blogd/go.mod`).

### 경계

- **blogd는 블로그 페이지를 그리지 않는다.** 특정 블로그의 디자인, 레이아웃, 문구가 blogd에 들어가면 경계를 어긴 것이다.
- **web은 읽기만 한다.** 로그인과 편집 기능을 넣지 않는다. 쓰기는 croffle-dashboard가 blogd 관리 API로 한다.
- **web은 blogd 내부를 모른다.** `packages/blog-client`(= `api/openapi.yaml`)로만 대화한다.
- **브라우저는 blogd를 직접 부르지 않는다.** web의 서버 쪽(페이지, `/api/*` 엔드포인트)에서 부른다.

## 2. 불변식

바꿔야 하면 코드보다 먼저 사용자와 상의한다.

### 2.1 API 계약

- `/v1`은 깨지 않는다. 필드 추가는 되고, 이름 변경, 삭제, 의미 변경은 `/v2`로.
- 계약을 바꿀 때는 `api/openapi.yaml` → blogd 구현 → `packages/blog-client` 재생성을 같이 한다.
- `/v1`은 인증 없는 읽기 전용이다. 쓰기는 `/admin/v1`에만 있고 Dex 액세스 토큰(Bearer)으로 인증한다. 쿠키 세션은 쓰지 않는다.

### 2.2 테넌트

- 모든 블로그 테이블에 `blog_id`가 있고, **모든 쿼리가 `blog_id`로 거른다.** 예외 없음.
- 권한은 `memberships(blog_id, user_id, role)`로만 판단한다. 다른 블로그의 데이터를 건드리는 경로가 없는지 테스트로 확인한다.

### 2.3 읽기 경로

- 마크다운 렌더링, 하이라이트, 목차, 읽는 시간, 검색 색인, 이미지 변형은 **저장/업로드 시점에** 한다. 공개 요청에서 계산하지 않는다.
- 공개 요청은 LLM, Cloudflare, Directus 같은 외부 서비스를 부르지 않는다.
- 공개 엔드포인트 하나는 고정된 적은 수의 쿼리로 끝난다. N+1 금지.

### 2.4 쓰기와 후속 작업

- 글과 미디어를 바꾸는 모든 경로는 **같은 트랜잭션에서** `outbox`에 이벤트를 남긴다.
- 요약, purge, IndexNow, 웹훅 전달은 작업자만 한다. 요청 처리 중에 직접 부르지 않는다.
- 작업은 여러 번 실행돼도 결과가 같아야 한다(재시도되기 때문이다).

### 2.5 본문 HTML

- `content_html`은 디자인과 무관한 의미 HTML이다. 인라인 스타일과 특정 디자인 시스템 클래스(`bn-*` 등)를 넣지 않는다.
- 훅은 [docs/design/README.md](docs/design/README.md)의 표에 있는 것만 쓴다. 바꾸면 그 표와 렌더러 골든 테스트를 같이 고친다.

### 2.6 SEO/AEO (web)

- 공개 페이지의 **첫 응답 HTML에 본문, 제목, 메타, JSON-LD가 다 있어야 한다.** 본문을 JS로 채우는 공개 페이지를 만들지 않는다.
- 공개 URL `/posts/{number}-{slug}`는 바꾸지 않는다. 바뀌면 blogd의 `redirects`에 301을 남긴다.
- 페이지를 추가하면 canonical, OG, JSON-LD, sitemap 포함 여부, `noindex` 여부를 함께 정한다. 검색 결과 페이지는 `noindex`.

## 3. blogd (Go)

<!-- TODO(M0): Go 버전, golangci-lint 설정, sqlc, goose를 고정하면 이 절의 도구 이름을 확정한다 -->

- 라우팅은 표준 `net/http`(`ServeMux` 패턴). DB는 `pgx` + `sqlc`, 마이그레이션은 `goose`. 다른 것을 들이려면 먼저 묻는다.
- `gofmt`/`goimports`, `golangci-lint`를 통과한다. `//nolint`는 기본 금지. 불가피하면 규칙 이름과 이유를 적고 사용자에게 먼저 묻는다.
- 에러는 감싸서 올리고(`fmt.Errorf("load post %d: %w", n, err)`), HTTP 경계에서 한 번만 상태 코드로 바꾼다.
- SQL을 문자열로 조립하지 않는다. sqlc 생성 쿼리나 파라미터 바인딩만 쓴다.
- `context.Context`는 첫 인자. 핸들러에서 받은 것을 끝까지 넘긴다.
- 패키지 이름은 짧은 소문자 한 단어, 파일 이름은 snake_case.
- 순수 로직(렌더러, slug, 읽는 시간, 날짜)은 테이블 테스트. 렌더러는 입력 마크다운과 기대 HTML의 골든 파일로 테스트한다.
- DB가 필요한 테스트는 `deploy/compose.yaml`의 테스트 DB를 쓰고 빌드 태그 `integration`을 붙인다.
- 날짜는 UTC로 저장하고, 표시용 변환(KST)은 web에서 한다.

## 4. web (Astro)

<!-- TODO(M2): Astro 버전, 파일 이름 규칙, 린트 설정을 정하면 확정한다 -->

- SSR(node 어댑터). 클라이언트 JS는 검색 팔레트처럼 꼭 필요한 곳의 아일랜드만.
- 스타일은 bluenyang 토큰과 `bn-*` 부품만 쓴다. 색 hex를 쓰지 않는다.
- 부품을 페이지에서 고치지 않는다(높이, 패딩, 반경, 굵기, 포커스 링). 크기가 없으면 디자인 시스템에 변형을 추가하고 다시 export한다.
- 상호작용은 `behaviors.js`와 `data-bn-*`로 붙인다.
- `web/src/design/`은 생성물이다. `~/ww/design-system`에서 `pnpm ds export bluenyang --to web/src/design`으로만 갱신한다.
- 문구는 DESIGN.md의 "Voice and content"를 따른다: 한국어 먼저, 도움말과 빈 상태는 해요체, 공지와 오류는 합니다체, 이모지 없음, 버튼은 동작 동사.
- 접근성: `<time datetime>`, 의미 있는 `alt`, 아이콘만 있는 버튼에는 이름, 320px 폭에서 깨지지 않을 것.
- 화면을 바꿨으면 Paper(라이트)와 Night(다크)를 390px과 1440px 폭에서 눈으로 확인한다.

## 5. 검증

작업을 끝냈다고 보고하기 전에 실제로 실행하고 결과를 확인한다. 실패하면 실패했다고 그대로 보고한다.
건드린 부분에 해당하는 것만 돌려도 되지만, 무엇을 돌렸고 무엇을 건너뛰었는지 보고에 적는다.

<!-- TODO(M0): 루트 스크립트(또는 justfile)로 아래 명령을 묶는다 -->

```bash
# blogd
cd blogd && go vet ./... && golangci-lint run && go test ./...
cd blogd && go test -tags=integration ./...          # deploy/compose.yaml의 DB가 떠 있어야 한다
# 계약과 클라이언트
pnpm --filter @bluenyang/blog-client generate && git diff --exit-code packages/blog-client
# web
pnpm --filter web lint && pnpm --filter web astro check && pnpm --filter web build
```

- 공개 페이지를 바꿨으면 `curl -s`로 받은 HTML에 본문과 JSON-LD가 들어 있는지 확인한다(JS 없이).
- 마이그레이션을 추가했으면 빈 DB에서 올리고 내리는 것까지 확인한다.

## 6. 커밋

Conventional Commits. 제목은 소문자, 명령형, 마침표 없음. 한 커밋 안에서 영어와 한국어를 섞지 않는다.

```
<type>(<scope>): <subject>
```

- type: `feat` `fix` `docs` `chore` `ci` `refactor` `test` `perf` `style`
- scope: `blogd` `api` `web` `client` `deploy` `docs` (blogd 안은 `blogd/render`처럼 좁혀도 된다)
- 논리 단위로 쪼개고, 포맷만 바꾼 변경은 섞지 않는다.
- 사용자가 요청하지 않으면 커밋, 푸시하지 않는다. `master`에 직접 커밋하지 않는다.
  M3 전환 전까지 작업 브랜치는 `rewrite/monorepo`에서 갈라진다.

## 7. 작업 시 주의

- 비밀값은 코드와 커밋에 넣지 않는다. 환경변수로 주입하고, 추가하면 `.env.example`과 README의 표를 같이 고친다.
- 의존성은 최소로. Go는 표준 라이브러리 우선, JS는 이미 있는 것을 먼저 찾는다.
- 생성물(sqlc 출력, `packages/blog-client`의 생성 코드, `web/src/design/`, 빌드 결과)은 직접 고치지 않는다.
- lockfile(`pnpm-lock.yaml`, `go.sum`)은 손으로 고치지 않는다.
- 스택이나 규칙 자체를 바꾸는 변경(린트 설정, 툴체인, 2절 불변식)은 실행 전에 사용자에게 확인받는다.
- Directus에 쓰는 코드를 만들지 않는다. Directus는 `blogd import directus`의 읽기 원천일 뿐이다.
- 끝난 로드맵 항목은 [roadmap.md](docs/roadmap.md)에 표시하고, 새로 정한 것은 [decisions.md](docs/decisions.md)에 적는다.
