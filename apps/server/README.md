# apps/server (blogd)

여러 블로그가 함께 쓰는 콘텐츠 API 서버. 설계는 [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md) 2절.

> 코드는 v0.2.0에서 만든다. 지금은 빌드 파일(`Containerfile`)과 린트 설정(`.golangci.yml`)만 있다.

```bash
go run ./cmd/blogd serve            # :8080
go run ./cmd/blogd migrate up
go test ./...                       # 단위
go test -tags=integration ./...     # compose.dev의 postgres 필요
golangci-lint fmt && golangci-lint run
```
