# apps/server (blogd)

여러 블로그가 함께 쓰는 콘텐츠 API 서버. 설계는 [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md) 2절.

```bash
export BLOGD_DATABASE_URL='postgres://blogd:blogd@127.0.0.1:55432/blogd?sslmode=disable' # trufflehog:ignore (dev only)
export BLOGD_PUBLIC_MEDIA_URL=http://localhost:59000/blog-media
go run ./cmd/blogd migrate up       # 스키마를 만든다. serve는 스키마를 바꾸지 않는다
go run ./cmd/blogd serve            # :8080
go run ./cmd/blogd healthcheck      # 떠 있는 서버 확인
go run ./cmd/blogd import directus --blog bluenyang   # Directus에서 가져오기 (docs/INSTALLATION.md)
go test -race ./...
golangci-lint fmt && golangci-lint run
```

`/healthz`는 프로세스가 살아 있는지, `/readyz`는 DB가 답하고 스키마가 이 바이너리와 맞는지 답한다. 준비되지 않은 이유는 로그에만 남는다.

| 폴더                      | 무엇                                                         |
| ------------------------- | ------------------------------------------------------------ |
| `cmd/blogd/`              | 명령과 종료 코드                                             |
| `internal/config/`        | 환경변수 읽기                                                |
| `internal/api/`           | HTTP 경계: 경로, 요청 로그, 서버 수명                        |
| `internal/content/`       | 공개 글과 사이트 설정을 한 시점의 스냅샷으로 묶기            |
| `internal/store/`         | DB 연결, 트랜잭션, 마이그레이션 실행                         |
| `internal/store/queries/` | sqlc가 읽는 쿼리. 결과는 `internal/store/db/`(고치지 않는다) |
| `internal/render/`        | 마크다운을 본문 HTML, 목차, 읽는 시간으로 바꾸기             |
| `internal/directus/`      | Directus 읽기. 시험용 가짜 서버는 `directustest/`            |
| `internal/media/`         | 이미지의 종류와 크기 확인, 변형본, S3                        |
| `internal/importer/`      | 가져오기: 확인 → 이미지 → 렌더링 → DB → 보고서               |
| `internal/dburl/`         | DB 접속 문자열 검사와 기본값                                 |
| `internal/dbtest/`        | 통합 테스트용 임시 DB                                        |
| `migrations/`             | 스키마. goose 형식의 SQL                                     |

## 스키마와 쿼리

- 마이그레이션은 `migrations/NNNNN_<이름>.sql`로 더한다. 이미 배포한 파일은 고치지 않는다.
- `migrate down`은 마지막 하나를 되돌린다. 그 마이그레이션이 만든 테이블의 데이터도 지워진다.
- 다른 트랜잭션이 테이블을 쥐고 있으면 30초 뒤 실패한다. 그 트랜잭션이 끝난 뒤 다시 돌린다. 더 기다리려면 접속 URL에 `lock_timeout`을 적는다.
- DB의 스키마가 바이너리보다 새로우면 `up`, `down`, `status`가 모두 실패한다. 맞는 버전의 이미지로 돌린다.
- 쿼리나 마이그레이션을 바꾸면 저장소 루트에서 `script/sqlc.sh generate`를 돌린다(Docker 필요). CI가 `diff`로 확인한다.
- `api/openapi.yaml`을 바꾸면 `script/openapi.sh`로 검사한다(Docker 필요).

## 통합 테스트

DB가 필요한 테스트는 빌드 태그 `integration`이 붙어 있다. 테스트마다 임시 DB를 만들고 지우므로 개발용 데이터는 건드리지 않는다.

```bash
# 저장소 루트에서
docker compose -f docker/compose.yaml -f docker/compose.dev.yaml up -d postgres
cd apps/server
export BLOGD_TEST_DATABASE_URL='postgres://blogd:blogd@127.0.0.1:55432/blogd?sslmode=disable' # trufflehog:ignore (dev only)
go test -race -tags=integration ./...
```

DB 이름은 URL의 경로에 적는다. `dbname`, `database` 매개변수는 임시 DB 대신 쓰던 DB에 접속하게 하므로 거절한다.
`BLOGD_TEST_DATABASE_URL`이 없으면 건너뛴다. CI에서는 실패한다.

## 설정

설정은 [docs/INSTALLATION.md](../../docs/INSTALLATION.md)의 표를 본다. 로그는 JSON으로 표준 오류에 쓴다.
