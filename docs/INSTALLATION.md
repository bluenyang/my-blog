# 설치와 실행

> server는 v0.2.0부터 이 문서대로 띄울 수 있다. web은 v0.3.0에서 채운다.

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

`http://<staging-host>:8910`에서 열리고 `10.73.0.0/16`에서만 접근된다. 모든 응답에 `X-Robots-Tag: noindex`가 붙는다. v0.2.0에서는 server만 띄우고, web은 v0.3.0부터 `.env`에 `COMPOSE_PROFILES=web`을 적어 함께 띄운다.

### 처음 한 번

1. **이미지를 만든다.** GitHub Actions의 `Release`를 `version`에 `0.2.0`을 적고 `dryrun=true`로 돌려 확인한 뒤 `dryrun=false`로 돌린다. 첫 릴리스라 비워 두면 `v0.0.1`이 된다. GHCR 패키지는 처음에 비공개다. 패키지 설정에서 공개로 바꾸거나, 스테이징 호스트에서 `read:packages` 토큰으로 `docker login ghcr.io`를 한다.

2. **DB를 만든다.** Postgres 관리자로 `psql`에 접속해 실행한다. `\password`가 비밀번호를 물어본다.

   ```sql
   CREATE ROLE blogd LOGIN;
   \password blogd
   CREATE DATABASE blogd OWNER blogd;
   ```

3. **버킷을 만든다.** 누구나 `blogs/`의 파일을 읽을 수 있지만 목록은 볼 수 없게 한다. `<alias>`는 `mc alias set`으로 등록한 이름이다.

   ```bash
   cat > public-read.json <<'JSON'
   {
     "Version": "2012-10-17",
     "Statement": [
       { "Effect": "Allow", "Principal": { "AWS": ["*"] }, "Action": ["s3:GetObject"], "Resource": ["arn:aws:s3:::blog-media/blogs/*"] }
     ]
   }
   JSON
   mc mb <alias>/blog-media
   mc anonymous set-json public-read.json <alias>/blog-media
   ```

   blogd에는 관리자 키 대신 이 버킷만 쓰는 키를 준다. 필요한 권한은 버킷의 `s3:ListBucket`과 `blog-media/*`의 `s3:GetObject`, `s3:PutObject`다.

4. **파일을 놓는다.** 호스트에 `docker/compose.yaml`, `docker/Caddyfile`, `docker/.env.example`을 한 폴더에 두고 `.env`를 채운다. `.env`는 비밀값이 있으므로 `chmod 600`을 한다.

   ```bash
   cp .env.example .env && chmod 600 .env
   chmod 644 Caddyfile      # gateway는 root가 아닌 사용자로 읽는다
   ```

   `IMAGE_TAG`는 `latest` 대신 버전(`v0.2.0`)을 적는다. 그래야 무엇이 떠 있는지 알고 되돌릴 수 있다. `GATEWAY_BIND`에는 호스트의 랩 주소를, `DATA_NETWORK`와 `STORAGE_NETWORK`에는 Postgres와 MinIO가 붙어 있는 Docker 네트워크를 적는다.

5. **띄운다.**

   ```bash
   docker compose pull
   docker compose run --rm server migrate up
   docker compose run --rm server import directus --blog bluenyang
   docker compose up -d
   ```

6. **확인한다.** 랩의 다른 컴퓨터에서 연다. 호스트 자신이 부르면 Docker 내부 주소로 보여 403이 나올 수 있다.

   ```bash
   curl -i http://<staging-host>:8910/readyz                                             # 200 ok
   curl -s --compressed http://<staging-host>:8910/v1/blogs/bluenyang/snapshot | head -c 300
   ```

   랩 대역 밖(예: 휴대전화의 LTE)에서는 열리지 않아야 한다. `/`는 web을 띄우기 전까지 503이다.

### 새 버전으로 올리기

DB를 백업하고 `.env`의 `IMAGE_TAG`를 바꾼 뒤 돌린다. server는 스키마를 스스로 바꾸지 않고, 스키마가 맞지 않으면 `/readyz`가 503으로 답한다(이유는 로그에 있다). `migrate status`로 어디까지 적용됐는지 본다.

```bash
docker compose pull
docker compose run --rm server migrate up
docker compose up -d
```

### 되돌리기

스키마가 그대로인 버전이면 `IMAGE_TAG`만 예전으로 바꿔 `docker compose up -d`를 한다.

스키마가 바뀌었으면 server를 멈추고 **새 이미지로** 스키마를 먼저 내린다. 떠 있는 새 server는 내린 스키마에서 오류를 낸다. 예전 이미지에는 새 마이그레이션이 없다. `migrate down`은 한 번에 하나씩 되돌리므로 올릴 때 적용된 수만큼 돌린다. 지운 열과 표의 데이터는 돌아오지 않으니 필요하면 백업을 되돌린다.

```bash
docker compose stop gateway server
docker compose run --rm server migrate down     # 새 IMAGE_TAG인 채로
# .env의 IMAGE_TAG를 예전 버전으로 바꾼다
docker compose up -d                            # 끝나면 /readyz와 snapshot을 확인한다. web을 띄웠으면 /도
```

백업을 되돌렸으면 server를 띄우기 전에 `UPDATE blogs SET content_epoch = gen_random_uuid();`를 실행한다([이유](ARCHITECTURE.md#4-환경과-배포)).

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
| `COMPOSE_PROFILES`                                        | compose     | `web`이면 web까지 띄운다. 비우면 server와 gateway만                                            |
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
