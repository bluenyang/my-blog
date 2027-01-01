#!/usr/bin/env bash
# apps/server의 쿼리에서 Go 코드를 만든다. Docker가 필요하다.
#
#   script/sqlc.sh generate   internal/store/db를 다시 만든다
#   script/sqlc.sh diff       커밋된 코드가 최신이 아니면 실패한다
set -euo pipefail

image="sqlc/sqlc:1.32.0"
server="$(cd "$(dirname "${BASH_SOURCE[0]}")/../apps/server" && pwd)"

if [ $# -ne 1 ] || { [ "$1" != generate ] && [ "$1" != diff ]; }; then
  echo "usage: sqlc.sh generate | diff" >&2
  exit 2
fi

# diff는 파일을 고치지 않는다
mode=rw
if [ "$1" = diff ]; then mode=ro; fi

docker run --rm --network none --user "$(id -u):$(id -g)" \
  -v "$server:/src:$mode" -w /src "$image" "$1"
