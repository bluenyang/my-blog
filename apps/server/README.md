# apps/server (blogd)

여러 블로그가 함께 쓰는 콘텐츠 API 서버. 설계는 [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md) 2절.

```bash
go run ./cmd/blogd serve            # :8080
go run ./cmd/blogd healthcheck      # 떠 있는 서버 확인
go test -race ./...
golangci-lint fmt && golangci-lint run
```

| 폴더               | 무엇                                  |
| ------------------ | ------------------------------------- |
| `cmd/blogd/`       | 명령과 종료 코드                      |
| `internal/config/` | 환경변수 읽기                         |
| `internal/api/`    | HTTP 경계: 경로, 요청 로그, 서버 수명 |

설정은 [docs/INSTALLATION.md](../../docs/INSTALLATION.md)의 표를 본다. 로그는 JSON으로 표준 오류에 쓴다.
