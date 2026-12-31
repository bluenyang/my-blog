# 설치와 실행

> 상태: 골격. 각 항목은 해당 버전(server v0.2.0, web v0.3.0)에서 채운다.

## 필요한 것

| 도구                        | 버전                                         | 용도                                  |
| --------------------------- | -------------------------------------------- | ------------------------------------- |
| Node                        | `.node-version` (24)                         | web, 도구                             |
| pnpm                        | `package.json`의 `packageManager` (corepack) | JS 워크스페이스                       |
| Go                          | `apps/server/go.mod`                         | server                                |
| golangci-lint               | v2                                           | Go 포맷, 린트                         |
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
(cd apps/server && go run ./cmd/blogd migrate up && go run ./cmd/blogd serve)
pnpm --filter ./apps/web dev
```

| 주소                           | 무엇                       |
| ------------------------------ | -------------------------- |
| http://localhost:4321          | web (vite)                 |
| http://localhost:8080          | server                     |
| localhost:55432                | Postgres (`blogd`/`blogd`) |
| http://localhost:59000, :59001 | S3(RustFS) API, 콘솔       |

## 스테이징 (홈랩)

```bash
cd docker
cp .env.example .env          # 값 채우기
docker compose pull && docker compose up -d
```

`http://<staging-host>:8910`에서 열리고 `10.73.0.0/16`에서만 접근된다. `X-Robots-Tag: noindex`가 붙는다.

## 환경변수

`docker/.env.example`이 원본이다. 변수를 추가하면 이 표도 고친다.

| 변수                                                      | 쓰는 곳          | 설명                                                                                                          |
| --------------------------------------------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------- |
| `IMAGE_TAG`                                               | compose          | 배포할 이미지 태그 (`v0.2.0`, `latest`)                                                                       |
| `GATEWAY_BIND`, `GATEWAY_PORT`                            | compose          | 스테이징 gateway가 묶일 주소와 포트 (기본 `127.0.0.1:8910`)                                                   |
| `GATEWAY_ALLOW`                                           | gateway          | 접근을 허용할 대역 (기본 `10.73.0.0/16`)                                                                      |
| `DATA_NETWORK`, `STORAGE_NETWORK`                         | compose          | Postgres, MinIO가 있는 외부 네트워크 이름                                                                     |
| `BLOGD_HTTP_ADDR`                                         | server           | 듣는 주소 (기본 `:8080`)                                                                                      |
| `BLOGD_DATABASE_URL`                                      | server           | PostgreSQL 접속 문자열                                                                                        |
| `BLOGD_S3_ENDPOINT`, `BLOGD_S3_REGION`, `BLOGD_S3_BUCKET` | server           | 미디어 저장소                                                                                                 |
| `BLOGD_S3_ACCESS_KEY`, `BLOGD_S3_SECRET_KEY`              | server           | 미디어 저장소 자격 증명                                                                                       |
| `BLOGD_PUBLIC_MEDIA_URL`                                  | server           | 공개 응답에 쓰는 미디어 URL 접두사                                                                            |
| `BLOGD_DIRECTUS_URL`, `BLOGD_DIRECTUS_TOKEN`              | server           | `blogd import directus` 전용                                                                                  |
| `BLOG_SLUG`                                               | web              | 이 web이 보여줄 블로그                                                                                        |
| `BLOGD_URL`                                               | web, 사이트 빌더 | 부르는 blogd 주소. 빌더와 스테이징은 내부 네트워크, 운영 web(Workers)의 검색은 `https://blogapi.bluenyang.kr` |
| `PUBLIC_SITE_URL`                                         | web              | canonical, sitemap의 기준 URL                                                                                 |
