#!/usr/bin/env bash
# 스테이징 gateway(docker/Caddyfile)가 허용한 대역만 들이는지 확인한다. Docker가 필요하다.
set -uo pipefail

root="$(git rev-parse --show-toplevel)"
fail=0
container=""
trap '[ -z "$container" ] || docker rm -f "$container" >/dev/null 2>&1' EXIT

status() { # allow path -> 상태 코드. 뒤에 server와 web이 없으므로 통과하면 503이다
  container="$(docker run -d --rm -e GATEWAY_ALLOW="$1" -p 127.0.0.1::8910 \
    -v "$root/docker/Caddyfile:/etc/caddy/Caddyfile:ro" caddy:2-alpine)" || return 1
  local port
  port="$(docker port "$container" 8910/tcp | head -n1 | sed 's/.*://')"
  curl -s -o /dev/null -w '%{http_code}' --retry 20 --retry-delay 1 --retry-all-errors --max-time 5 \
    -H 'X-Forwarded-For: 192.0.2.1' "http://127.0.0.1:$port$2"
  docker rm -f "$container" >/dev/null 2>&1
  container=""
}

check() { # name expected actual
  if [ "$2" != "$3" ]; then fail=1; printf 'FAIL %s: expected %s, got %s\n' "$1" "$2" "$3"; fi
}

for path in / /healthz /v1/blogs/x/snapshot /admin/v1/x; do
  # 192.0.2.0/24는 문서용 대역이라 실제 요청이 올 수 없다. 머리말로 속여도 막혀야 한다
  check "outside $path" 403 "$(status 192.0.2.0/24 "$path")"
done
check "inside /" 503 "$(status '0.0.0.0/0 ::/0' /)"

[ "$fail" -eq 0 ] && echo "gateway ok"
exit "$fail"
