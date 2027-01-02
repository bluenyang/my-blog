# 아키텍처

BlueNyang 블로그(`blog.bluenyang.kr`)와 croffle 팀 블로그가 함께 쓰는 콘텐츠 API 서버 `blogd`(`apps/server`), 그리고 BlueNyang 블로그의 프런트엔드 `web`(`apps/web`).
시스템 모델은 [model/](model/)에 있고, 이 문서와 다르면 모델이 맞다. 결정의 경위는 [DECISIONS.md](DECISIONS.md), 진행 순서는 [ROADMAP.md](../ROADMAP.md)에 있다.

---

## 1. 한눈에

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="diagrams/architecture-dark.svg">
  <img src="diagrams/architecture-light.svg" alt="독자는 Cloudflare의 web에서 미리 만든 페이지를 읽는다. 홈랩의 blogd가 글을 저장하면 사이트 빌더가 페이지를 만들어 web에 배포한다. 글은 dashboard에서 쓴다.">
</picture>

독자의 요청은 홈랩을 거치지 않으므로, 홈랩이 꺼져 있어도 글을 읽고 검색할 수 있다.
홈랩으로 들어오는 요청(`blogapi.bluenyang.kr`)은 Cloudflare와 Traefik을 거친다. 본문 이미지도 홈랩의 MinIO에서 나온다(그림에는 없다). 그림은 `docs/diagrams/architecture.mjs`로 만든다.

| 구성 요소             | 하는 일                                                                                                                                 | 하지 않는 일                                                   |
| --------------------- | --------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| **blogd**             | 콘텐츠 저장, 저장 시 렌더링, 읽기 API, 관리 API, 작업자(요약, 이미지 변형, 빌드 요청, IndexNow)                                         | 블로그 페이지를 그리지 않는다. 디자인, 레이아웃, 문구를 모른다 |
| **web**               | BlueNyang 블로그의 화면(Astro). Cloudflare Workers에서 미리 만든 파일을 내보내고, 파일이 없는 글 URL의 301, 404, 410만 요청 때 처리한다 | 로그인, 편집. DB 접근                                          |
| **사이트 빌더**       | 홈랩에서 Astro로 모든 페이지를 만들어 web에 배포한다                                                                                    | 외부 요청을 받지 않는다. blogd의 요청만 받는다                 |
| **croffle-dashboard** | 글 작성과 관리(기존 편집기). 팀 이전 때 blogd의 관리 API에 붙는다                                                                       |                                                                |
| **Directus**          | 이전 전까지의 원본. 이전이 끝나면 내린다                                                                                                |                                                                |

블로그마다 디자인과 레이아웃이 완전히 다를 수 있으므로, 화면은 블로그마다 독립된 web이 맡고 blogd는 콘텐츠만 다룬다.

---

## 2. blogd

### 2.1 API

| 경로                         | 인증                             | 쓰는 쪽           |
| ---------------------------- | -------------------------------- | ----------------- |
| `GET /v1/blogs/{blog}/...`   | 없음 (rate limit)                | 각 블로그의 web   |
| `/admin/v1/blogs/{blog}/...` | Dex가 발급한 액세스 토큰(Bearer) | croffle-dashboard |
| `/healthz`, `/readyz`        | 없음                             | 오케스트레이터    |

- 호스트는 하나: `blogapi.bluenyang.kr`. 블로그는 경로의 `{blog}`(slug)로 고른다.
- 읽기 API의 계약은 `apps/server/api/openapi.yaml`이 원본이다. `/v1`은 깨지 않는다(필드 추가만).
- 글 URL은 **번호로 찾고 상태로 먼저 답을 정한다.** slug는 발행된 글에서만 비교한다.
  1. 발행했다가 지운 글, 완전히 지운 글: slug와 상관없이 410
  2. 초안(되돌린 글 포함), 발행한 적 없이 지운 글, 없는 번호: 404
  3. 발행된 글: slug가 지금과 같으면 200, 다르면 지금 URL로 301 (`.md`는 `.md`로)

  blogd의 읽기 API는 이 규칙으로 답한다. web은 같은 규칙을 빌드 때 받은 번호별 상태표(지금 slug, 지운 번호)로 스스로 적용하므로 blogd를 부르지 않는다.

- 관리 API는 **쿠키가 아니라 Bearer 토큰**을 받는다. dashboard(`dashboard.croffledev.kr`)와 API(`bluenyang.kr`)가 서로 다른 사이트라
  쿠키 세션은 브라우저의 서드파티 쿠키 차단에 걸린다. dashboard가 Dex와 직접 OIDC(Authorization Code + PKCE)를 하고,
  blogd는 Dex의 JWKS로 토큰을 검증한 뒤 `memberships`로 블로그별 권한을 확인한다.
- 사이트 빌더는 홈랩 내부 네트워크로 blogd를 부른다. 운영 web은 blogd를 부르지 않는다. 검색은 빌드할 때 만든 검색 파일에서 브라우저가 찾는다(D43). `blogapi.bluenyang.kr`은 dashboard나 팀 블로그가 붙을 때 공개한다.

### 2.2 저장할 때 하는 일

공개 요청에서는 계산하지 않는다. 글을 저장하거나 발행할 때 한 번 한다.

1. 마크다운 파싱(goldmark + GFM, 각주, 콜아웃) → 디자인과 무관한 의미 HTML
2. 코드 하이라이트(chroma, 클래스 모드)
3. 제목 `id`, 목차 JSON, 읽는 시간(한국어 기준)
4. 본문 이미지 URL을 변형본으로 바꾸고 `width`/`height`를 넣는다
5. 검색 색인(`pg_bigm` 또는 `pg_trgm`). BlueNyang web은 쓰지 않으므로 v0.2.0에서는 만들지 않는다. 팀 블로그나 dashboard에 본문 검색이 필요해질 때 `/v1`의 `query`와 함께 만든다
6. 같은 트랜잭션에서 outbox에 이벤트 기록(2.4)

본문 HTML의 훅은 정해진 것만 쓴다: 제목 `id`, chroma 토큰 클래스, `data-callout`, 이미지 크기. 인라인 스타일과 특정 디자인 시스템의 클래스는 넣지 않는다.
각 web이 이 훅을 자기 디자인 시스템으로 칠한다. 직접 렌더링하고 싶은 web을 위해 `content_md`와 목차 JSON도 함께 준다.

### 2.3 미디어

- MinIO에 버킷을 만든다(블로그별 버킷 또는 공용 버킷 + `blogs/{blog_id}/` 접두사, 구현 때 정한다).
- dashboard는 blogd에서 presigned PUT URL을 받아 MinIO에 바로 올린다. 업로드가 끝나면 blogd에 알리고, 작업자가 변형본(webp, 너비 480/960/1280)과 크기를 만든다.
- 공개 응답에는 변형본 URL만 나간다. 요청 시점 변환은 하지 않는다.

### 2.4 Outbox와 작업자

글 저장과 "그 뒤에 할 일"을 같은 트랜잭션에 기록하고, 작업자가 따로 처리한다.

```sql
BEGIN;
  UPDATE posts SET ... WHERE blog_id = $2 AND id = $1;
  INSERT INTO outbox(blog_id, trigger, job, payload) VALUES
    ($2, 'post.published', 'summary.generate', '{"post_id": 12}'),
    ($2, 'post.published', 'site.build', '{"post_id": 12}');
COMMIT;  -- 글과 할 일이 함께 저장되거나 함께 사라진다

-- 작업자: 블로그마다 돌아가며 꺼낸다. 한 블로그의 작업이 밀려도 다른 블로그가 기다리지 않는다
-- 여러 개가 떠도 같은 행을 두 번 잡지 않는다
SELECT id, job, payload FROM outbox
WHERE blog_id = $1 AND done_at IS NULL AND run_after <= now()
ORDER BY id LIMIT 10 FOR UPDATE SKIP LOCKED;
-- 성공: done_at = now() / 실패: attempts + 1, run_after = now() + 백오프
```

- 요청 처리 중에 LLM이나 외부 웹훅을 부르지 않으므로, 그쪽이 느리거나 실패해도 저장은 영향을 받지 않는다.
- 프로세스가 죽어도 할 일이 남아 있어 다시 처리된다. 롤백된 변경이 밖으로 알려지지도 않는다.
- `LISTEN/NOTIFY`로 바로 깨운다. 큐를 위한 별도 인프라는 쓰지 않는다.

한 줄이 작업 하나다. 하나의 일(`trigger`)이 여러 작업(`job`)을 만들고, 작업마다 따로 재시도한다.
작업이 콘텐츠를 바꾸면(요약, 변형본) 같은 트랜잭션에서 다음 작업을 남긴다. Directus 가져오기도 다른 쓰기와 똑같이 남긴다.

일의 종류: `post.published`, `post.updated`, `post.unpublished`, `post.deleted`, `post.restored`, `post.purged`, `media.uploaded`, `site.changed`. 외부 웹훅은 이것을 구독한다.
작업 종류: `summary.generate`, `media.variants`, `site.build`(사이트 빌더 호출), `indexnow.ping`(배포가 끝난 뒤에 남긴다), `webhook.deliver`(외부 자동화용 일반 웹훅), `post.purge`(되살릴 기간이 지난 글 지우기).

### 2.5 LLM 요약

blogd에 내장한다.

- 블로그 설정: 켜기/끄기, 공급자(OpenAI 호환 엔드포인트 URL, 모델 이름; 키는 환경변수), 프롬프트 템플릿.
- 편집기에서 요약을 직접 쓰면 그것을 쓴다. 비어 있거나 본문이 바뀌었을 때만 생성하고 `summary_source = llm`으로 표시한다.
- 공급자와 프롬프트는 구현할 때 지금 Directus Flow의 것을 옮겨 시작한다.

### 2.6 데이터 모델 (초안)

```
blogs(id, slug, title, description, public_url, content_version, content_epoch, deployed_version, next_post_number, settings...)
users(id, dex_subject, email, nickname, avatar_key)
memberships(blog_id, user_id, role)               -- owner | editor | author
posts(id, blog_id, number, slug, title, summary, summary_source, status, visibility,
      status_before_delete, restore_until,
      content_md, content_html, toc jsonb, reading_minutes, content_hash,
      author_id, category_id, series_id, series_position,
      cover_media_id, published_at, updated_at, search_text)  -- status: draft | published | deleted
post_tombstones(blog_id, number, purged_at)
post_revisions(blog_id, post_id, rev, content_md, created_by, created_at)
categories(id, blog_id, parent_id, slug, name, icon, sort)
tags(id, blog_id, slug, name)
series(id, blog_id, slug, name, description, icon, cover_media_id)
post_tags(blog_id, post_id, tag_id)
navigations(id, blog_id, parent_id, label, url, icon, sort)
media(id, blog_id, key, content_hash, mime, width, height, variants jsonb, alt)
outbox(id, blog_id, trigger, job, payload jsonb, attempts, run_after, created_at, done_at)
webhooks(blog_id, url, secret_ref, events)
redirects(blog_id, from_path, to_path)
legacy_ids(blog_id, entity, directus_id, user_id, category_id, tag_id, series_id, post_id, navigation_id, media_id)
                                                   -- entity에 맞는 열 하나만 채운다. 이전 검증용, 팀 이전 뒤 삭제
```

- 다른 블로그의 것을 참조할 수 없게 `(blog_id, id)` 복합 외래 키를 쓴다.
- 읽기 API는 공개 필드만 고른 응답을 준다. `dex_subject`, `search_text` 같은 내부 값과 초안은 나가지 않는다.
- 지금 있는 테이블과 열은 `apps/server/migrations/`가 원본이다. 위의 목록에는 나중 버전에서 더할 것(작업, 회원, 되살리기)도 들어 있다.
- 모든 블로그 테이블에 `blog_id`, 모든 쿼리가 `blog_id`로 거른다.
- 글은 카테고리 1개(필수), 시리즈 0~1개를 가진다. 글이 있는 카테고리는 지울 수 없다.
- 발행한 글은 초안으로 되돌릴 수 있다. `published_at`은 처음 발행한 때로 남고 다시 발행해도 바뀌지 않는다.
- 지운 글은 행을 남기고 `status`로 구분한다. `published_at`이 있으면 410, 없으면 404다. 지울 때 `restore_until`을 정한다(기본 30일 뒤, `blogs.settings`). 그 전까지 되살릴 수 있고 지우기 전 상태로 돌아간다. 작업자가 늦어도 이 시각이 지나면 되살릴 수 없다.
- 지울 때 `post.purge` 작업을 `run_after = restore_until`로 함께 남긴다. 작업은 한 트랜잭션에서 글을 잠그고, 지워진 상태이며 `restore_until`이 지났을 때만 글과 이력을 지운다. 되살렸다가 다시 지운 글을 예전 작업이 먼저 지우지 않는다. 발행한 적이 있는 `public` 글이면 `post_tombstones`에 번호만 남겨 계속 410으로 답한다. `protected` 글은 번호도 알리지 않으므로 남기지 않는다(404).
- 글 번호 `number`는 블로그 안에서만 증가하고 다시 쓰지 않는다. 공개 URL `/posts/{number}-{slug}`는 지금과 같다.

---

## 3. web (BlueNyang 블로그)

- Astro. 글, 목록, 분류, 피드, sitemap은 **빌드할 때 모두 만들고**(prerender), 파일이 없는 글 URL만 Cloudflare Workers에서 요청 때 처리한다. 기본 JS 0. 클라이언트 아일랜드는 검색 팔레트처럼 꼭 필요한 곳만.
- 화면마다의 데이터, 상태, 주소, SEO는 [화면 명세](design/screens/)에 있다.
- UI는 bluenyang 디자인 시스템(`~/ww/design-system`에서 export)과 [시안](design/mockup/)을 따른다. 상호작용은 디자인 시스템의 `behaviors.js`(`data-bn-*`).

### 빌드와 배포

**운영 사이트에 배포하는 곳은 사이트 빌더 하나다.** 두 곳이 배포하면 늦게 끝난 옛 빌드가 내린 글을 다시 올릴 수 있다.

1. 공개 내용이 바뀌는 트랜잭션마다 `blogs.content_version`을 1 올리고 `site.build` 작업을 남긴다. 발행, 수정, 되돌리기, 지우기, 되살리기가 모두 같은 길을 간다.
2. 작업자가 빌더에 "적어도 이 버전까지 배포해 달라"고 요청한다. 빌더는 몇 초 안에 온 요청을 하나로 묶고, 빌드가 도는 중에 온 요청은 다음 빌드로 넘긴다.
3. 빌더는 한 시점의 콘텐츠 전부(`SiteSnapshot`)를 받아 **사이트 전체를** 다시 만든다. 어떤 페이지가 바뀌었는지 따지지 않으므로 빠뜨리는 페이지가 없다.
4. 전부 성공했을 때만 배포하고 배포한 버전을 돌려준다. 요청한 버전 이상일 때만 작업이 끝난다. 이미 배포한 버전을 다시 요청하면 빌드 없이 바로 답하므로 재시도해도 안전하다.
5. `deployed_version`이 올라갔을 때만 작업자가 `indexnow.ping`을 남긴다.

디자인이나 코드가 바뀌면 GitHub Actions가 빌더 이미지를 만들고, 새 빌더가 뜨면서 한 번 빌드해 배포한다. 새 빌더는 옛 빌더가 멈춘 뒤에 띄운다.

**글을 내릴 때:** 배포가 끝날 때까지 옛 페이지가 열린다. dashboard는 `deployed_version`을 보고 "내리는 중"과 "내려감"을 구분해 보여 준다. 배포가 계속 실패하는데 급히 막아야 하면 Cloudflare 규칙으로 그 URL(HTML과 `.md`)을 직접 막는다. 절차는 운영 전환 전에 INSTALLATION.md에 적는다.

**캐시:** HTML, `.md`, 피드와 301, 404, 410 응답은 `Cache-Control: no-cache`로 매번 확인하게 한다. 되살린 글이 브라우저에 남은 410에 가려지지 않는다. 이름에 해시가 든 CSS, JS, 글꼴만 오래 캐시한다.

- 본문은 blogd가 이미 HTML로 만들어 두어 빌드는 화면에 끼우기만 한다. 비슷한 크기의 시험용 사이트(글 51개, 112페이지)에서 약 1초, 글 500개에서 1.4초였다(2026-12-31 측정). 업로드 시간은 아직 재지 않았다.
- 발행하거나 내린 글은 빌드와 배포가 끝나야 반영된다.
- 빌더의 Cloudflare 토큰은 이 Worker를 배포하는 권한만 갖는다.
- 본문 이미지는 홈랩의 MinIO에서 나온다. 키에 내용 해시를 넣고 오래 캐시하지만, 홈랩이 꺼졌을 때 캐시에 없는 이미지는 보이지 않는다.

### SEO/AEO

공개 페이지의 첫 응답 HTML에 본문, 메타, JSON-LD가 다 있어야 한다. Naver와 AI 수집기는 대부분 JS를 실행하지 않는다. 예외는 `noindex`인 검색 결과 화면이다(D43).

| 출력                                |                                                         |
| ----------------------------------- | ------------------------------------------------------- |
| HTML                                | 본문, canonical, OG, `<time datetime>`, `rel=prev/next` |
| JSON-LD                             | `Blog`, `BlogPosting`, `BreadcrumbList`, `Person`       |
| `/sitemap.xml`                      | `lastmod` = 수정일. noindex 페이지 제외                 |
| `/rss.xml`, `/feed.json`            | 빌더가 `SiteSnapshot`으로 만든다                        |
| `/posts/{n}-{slug}.md`, `/llms.txt` | 답변 엔진용 원문과 목록                                 |
| `robots.txt`                        | 막는 경로 없음. 색인하지 않을 화면은 `noindex`로 알린다 |

---

## 4. 환경과 배포

| 환경     | 어디서            | 어떻게                                                                                        | 접근                                                          |
| -------- | ----------------- | --------------------------------------------------------------------------------------------- | ------------------------------------------------------------- |
| 로컬     | 개발 머신         | server와 web은 로컬 프로세스(`go run`, vite). Postgres와 S3만 `compose.dev.yaml`로 컨테이너   | `localhost`                                                   |
| 스테이징 | 홈랩              | `docker/compose.yaml`. web도 홈랩에서 띄우고 gateway(Caddy)가 한 포트로 web과 server를 묶는다 | `http://<staging-host>:8910`, `10.73.0.0/16`에서만. `noindex` |
| 운영     | Cloudflare + 홈랩 | web은 Cloudflare Workers. blogd와 사이트 빌더는 홈랩 compose                                  | `blog.bluenyang.kr`, `blogapi.bluenyang.kr`                   |

- 컨테이너 빌드는 오래 걸리므로 확인과 테스트는 로컬 프로세스로 한다. 전체를 컨테이너로 확인할 때만 `docker compose -f docker/compose.yaml -f docker/compose.dev.yaml up --build`.
- 스테이징과 운영은 홈랩의 Postgres와 MinIO를 쓰고, DB와 버킷만 새로 만든다. 로컬은 S3 호환인 RustFS를 쓴다(MinIO 커뮤니티 이미지가 더 이상 배포되지 않고, 상용 배포판은 라이선스가 필요하다).
- 이미지는 release 워크플로가 GHCR에 올린다. `my-blog-web`은 사이트 빌더와 스테이징 web에 쓴다. 지금의 `apps/web/Containerfile`과 compose는 이전 설계(SSR 컨테이너)이므로 v0.3.0에서 고친다. 그때까지 compose의 web은 `COMPOSE_PROFILES=web`일 때만 뜨고, release는 코드가 있는 앱의 이미지만 만든다.
- 홈랩 정비 때 k8s로 옮긴다. blogd와 사이트 빌더는 무상태라 Deployment로 옮기면 된다. 마이그레이션은 `blogd migrate`(바이너리 안).
- 비밀값(DB, S3, Dex 클라이언트, LLM 키, Cloudflare 토큰)은 환경변수로만 주입한다. 목록은 [INSTALLATION.md](INSTALLATION.md).
- 백업은 홈랩의 Postgres/MinIO 백업 체계에 새 DB와 버킷을 추가한다.
- 백업을 되돌리면 `content_version`이 뒤로 간다. 예전 스냅샷이 304로 다시 쓰이지 않게, blogd를 띄우거나 다시 가져오기 전에 `UPDATE blogs SET content_epoch = gen_random_uuid()`를 실행한다.

---

## 5. 이전

지금은 새 글을 쓰지 않으므로 실시간 동기화 없이 한 번 옮긴다. 순서는 [ROADMAP.md](../ROADMAP.md).

- **BlueNyang 블로그**: `blogd import directus --blog bluenyang`으로 글, 분류, 시리즈, 내비게이션을 DB로, 파일을 MinIO로 옮긴다.
  web이 시안대로 완성되면 `blog.bluenyang.kr`을 Netlify에서 Cloudflare Workers로 바꾼다. 바꾸기 전에 기존 sitemap의 모든 URL이 새 사이트에서 200인지 확인한다.
- **팀 블로그**: 팀 UI가 준비되면 같은 명령으로 나머지 블로그를 옮기고, 같은 시점에 dashboard의 데이터 계층(`@directus/sdk`)과 로그인을 blogd로 바꾼 뒤 Directus를 내린다.
- 두 이전 사이에는 BlueNyang 글을 dashboard로 고칠 수 없다(dashboard가 아직 Directus를 보므로). 그 사이에 글을 써야 하면 dashboard를 먼저 블로그별로 blogd에 붙인다.

---

## 6. 저장소 구조

```
apps/server/            blogd (Go 모듈 github.com/bluenyang/my-blog/apps/server)
  cmd/blogd/            serve, migrate, import, healthcheck
  internal/             content, render, media, search, feed, outbox, summary, auth, directus, http/...
  migrations/           goose SQL
  api/openapi.yaml      읽기 API 계약
  Containerfile
apps/web/               Astro (미리 만들기 + Workers)
  src/design/bluenyang/ 디자인 시스템 export (생성물)
  Containerfile
packages/               adapter: openapi.yaml에서 생성한 TS 클라이언트, 프레임워크 연동 (팀 블로그용)
docker/                 compose.yaml, compose.dev.yaml, compose.example.yaml, Caddyfile, .env.example
docs/                   ARCHITECTURE, INSTALLATION, DECISIONS, design/, model/, public/
script/  test/  .agents/  .loctx/(로컬)
```

`apps/server` 안의 구조는 v0.2.0 intent에서 확정한다.
