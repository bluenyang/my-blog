# 설치와 실행

> 상태: 골격. 각 항목은 해당 버전(server v0.2.0, web v0.3.0)에서 채운다.

## 필요한 것

| 도구                        | 버전                                         | 용도                                  |
| --------------------------- | -------------------------------------------- | ------------------------------------- |
| Node                        | `.node-version` (24)                         | web, 도구                             |
| pnpm                        | `package.json`의 `packageManager` (corepack) | JS 워크스페이스                       |
| Go                          | `apps/server/go.mod`                         | server                                |
| golangci-lint               | 2.16 (CI와 같은 버전)                        | Go 포맷, 린트                         |
| Docker (compose v2.24 이상) |                                              | 의존 서비스, 배포, SysML 모델 검증    |
| trufflehog                  | 선택 (없으면 Docker 이미지로 실행)           | pre-push 비밀값 검사                  |
| codex, agy                  | 선택                                         | 리뷰, 시나리오 테스트 (AGENTS.md 3절) |

## 처음 받았을 때

```bash
corepack enable
pnpm install            # lefthook 훅 설치
bash script/init-loctx.sh
```

`core.hooksPath`가 설정돼 있으면(예: 예전 husky) lefthook이 설치를 건너뛴다. `git config --unset core.hooksPath` 후 `pnpm exec lefthook install`.

## 로컬 개발

```bash
cp docker/.env.example docker/.env
docker compose -f docker/compose.yaml -f docker/compose.dev.yaml up -d postgres s3
export BLOGD_DATABASE_URL='postgres://blogd:blogd@127.0.0.1:55432/blogd?sslmode=disable' # trufflehog:ignore (dev only)
export BLOGD_PUBLIC_MEDIA_URL=http://localhost:59000/blog-media
(cd apps/server && go run ./cmd/blogd migrate up && go run ./cmd/blogd serve)
pnpm --filter ./apps/web dev
```

| 주소                           | 무엇                       |
| ------------------------------ | -------------------------- |
| http://localhost:4321          | web (vite)                 |
| http://localhost:8080          | server                     |
| localhost:55432                | Postgres (`blogd`/`blogd`) |
| http://localhost:59000, :59001 | S3(RustFS) API, 콘솔       |

통합 테스트를 돌리는 방법은 [apps/server/README.md](../apps/server/README.md)에 있다.

## 스테이징 (홈랩)

```bash
cd docker
cp .env.example .env          # 값 채우기
docker compose pull
docker compose run --rm server migrate up
docker compose up -d
```

새 버전으로 올릴 때마다 `migrate up`을 먼저 돌린다. server는 스키마를 스스로 바꾸지 않고, 스키마가 맞지 않으면 `/readyz`가 503으로 답한다(이유는 로그에 있다). `migrate status`로 어디까지 적용됐는지 본다.

`http://<staging-host>:8910`에서 열리고 `10.73.0.0/16`에서만 접근된다. `X-Robots-Tag: noindex`가 붙는다.

## Directus에서 가져오기

```bash
blogd import directus --blog bluenyang          # 사람이 읽는 표
blogd import directus --blog bluenyang --json   # 같은 내용을 JSON으로
docker compose run --rm server import directus --blog bluenyang   # 컨테이너로
```

`BLOGD_DATABASE_URL`, `BLOGD_S3_*`, `BLOGD_PUBLIC_MEDIA_URL`, `BLOGD_DIRECTUS_URL`이 필요하다(`BLOGD_S3_REGION`은 생략할 수 있다). 먼저 `migrate up`을 돌리고 버킷을 만든다.
브라우저가 이미지를 바로 받으므로 버킷의 `blogs/*`는 누구나 읽을 수 있어야 한다. 버킷이 없으면 만들지 않고 실패한다.

- Directus에는 `GET`만 보낸다. 발행되고(`published`) 공개인(`public`) 글만 가져오고, 나머지는 번호를 보고서에 적는다.
- 몇 번을 돌려도 된다. 달라진 것만 고치고, 달라진 것이 없으면 "바뀐 것 없음"이 나온다. 공개 내용이 달라졌을 때만 콘텐츠 버전이 1 오른다.
- 이미지를 모두 올린 뒤 DB를 트랜잭션 하나로 쓴다. 이미지를 하나라도 받지 못하거나 원본에 문제가 있으면 목록을 보여 주고 1로 끝나며, DB는 그대로다. 고친 뒤 다시 돌리면 올려 둔 이미지를 쓴다.
- 전에 가져온 글이 Directus에서 사라지면 지우지 않고 보고서에 적는다. 공개를 그만둔 글은 초안으로 내린다.
- 토큰은 숨긴 글까지 읽을 수 있는 읽기 전용 토큰을 권한다. 토큰이 없거나 권한이 좁으면 숨긴 글이 "사라진 글"로 보여 **계속 공개된다**. 그때는 보고서의 "Directus에서 사라졌지만 지우지 않은 글"을 꼭 확인한다.
- 한 번에 하나만 돈다. 이미 도는 중이면 `another import is running`으로 바로 끝난다.
- `already used by another ...`는 blogd에 남는 글이 같은 번호를, 또는 남는 분류가 같은 slug를 쓰고 있다는 뜻이다(글의 slug는 겹쳐도 된다). 어느 쪽이 맞는지 정해 Directus나 blogd의 것을 바꾼 뒤 다시 돌린다.
- 원문의 이미지 주소도 `BLOGD_PUBLIC_MEDIA_URL` 아래의 주소로 바꿔 저장한다.
- 시각은 Directus가 시간대 없이 준다. 한국 시간으로 읽어 UTC로 저장한다.

가져온 글을 지금 사이트와 비교하려면 저장소 루트에서 돌린다. 다른 곳이 있으면 목록을 보여 준다.

```bash
psql "$BLOGD_DATABASE_URL" -tAc "SELECT json_build_object('number', p.number, 'slug', p.slug, 'publishedAt', p.published_at, 'html', p.content_html) FROM posts p JOIN blogs b ON b.id = p.blog_id WHERE b.slug = 'bluenyang' AND p.status = 'published' AND p.visibility = 'public' ORDER BY p.number" > /tmp/posts.ndjson
node script/compare-render.mjs https://blog.bluenyang.kr < /tmp/posts.ndjson
```

## 환경변수

`docker/.env.example`이 원본이다. 변수를 추가하면 이 표도 고친다.

| 변수                                                      | 쓰는 곳     | 설명                                                                                           |
| --------------------------------------------------------- | ----------- | ---------------------------------------------------------------------------------------------- |
| `IMAGE_TAG`                                               | compose     | 배포할 이미지 태그 (`v0.2.0`, `latest`)                                                        |
| `GATEWAY_BIND`, `GATEWAY_PORT`                            | compose     | 스테이징 gateway가 묶일 주소와 포트 (기본 `127.0.0.1:8910`)                                    |
| `GATEWAY_ALLOW`                                           | gateway     | 접근을 허용할 대역 (기본 `10.73.0.0/16`)                                                       |
| `DATA_NETWORK`, `STORAGE_NETWORK`                         | compose     | Postgres, MinIO가 있는 외부 네트워크 이름                                                      |
| `BLOGD_HTTP_ADDR`                                         | server      | 듣는 주소 (기본 `:8080`)                                                                       |
| `BLOGD_LOG_LEVEL`                                         | server      | `debug`, `info`, `warn`, `error` (기본 `info`)                                                 |
| `BLOGD_DATABASE_URL`                                      | server      | PostgreSQL 접속 URL. `serve`, `migrate`에 꼭 필요하다. 비밀번호의 특수문자는 퍼센트 인코딩한다 |
| `BLOGD_S3_ENDPOINT`, `BLOGD_S3_REGION`, `BLOGD_S3_BUCKET` | server      | 미디어 저장소의 주소(경로 없이), 리전(기본 `us-east-1`), 버킷. 버킷은 먼저 만들어 둔다         |
| `BLOGD_S3_ACCESS_KEY`, `BLOGD_S3_SECRET_KEY`              | server      | 미디어 저장소 자격 증명                                                                        |
| `BLOGD_PUBLIC_MEDIA_URL`                                  | server      | `serve`, `import`에 필요한 공개 이미지 주소. 바꾸면 다시 가져와야 본문에 반영된다              |
| `BLOGD_DIRECTUS_URL`, `BLOGD_DIRECTUS_TOKEN`              | server      | `blogd import directus` 전용. 토큰은 숨긴 글까지 읽는 읽기 전용을 권한다                       |
| `BLOG_SLUG`                                               | web         | 이 web이 보여줄 블로그                                                                         |
| `BLOGD_URL`                                               | 사이트 빌더 | 부르는 blogd 주소. 내부 네트워크 주소                                                          |
| `PUBLIC_SITE_URL`                                         | web         | canonical, sitemap의 기준 URL                                                                  |
