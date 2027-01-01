// Package migrations는 DB 스키마의 변경 이력을 바이너리에 담는다.
package migrations

import "embed"

// FS에는 goose가 읽는 SQL 파일이 있다.
//
//go:embed *.sql
var FS embed.FS
