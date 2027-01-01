#!/usr/bin/env bash
# 스테이징 gateway(docker/Caddyfile)가 허용한 대역만 들이고 알맞은 곳으로 넘기는지 확인한다. Docker가 필요하다.
set -uo pipefail

root="$(git rev-parse --show-toplevel)"
name="gateway-test-$$"
fail=0
cleanup() {
  docker rm -f "$name" "$name-server" >/dev/null 2>&1
  docker network rm "$name" >/dev/null 2>&1
}
trap cleanup EXIT

docker network create "$name" >/dev/null || exit 1
# server 대신 200으로 답하는 것. web은 띄우지 않는다
docker run -d --name "$name-server" --network "$name" --network-alias server caddy:2-alpine \
  caddy respond --listen :8080 server >/dev/null || exit 1

gateway() { # allow
  docker rm -f "$name" >/dev/null 2>&1
  docker run -d --name "$name" --network "$name" --user 65532:65532 -e GATEWAY_ALLOW="$1" -p 127.0.0.1::8910 \
    -v "$root/docker/Caddyfile:/etc/caddy/Caddyfile:ro" caddy:2-alpine >/dev/null || exit 1
  port="$(docker port "$name" 8910/tcp | head -n1 | sed 's/.*://')"
  for _ in $(seq 50); do curl -s -o /dev/null "http://127.0.0.1:$port/" && return; sleep 0.2; done
  echo "gateway did not start" >&2
  docker logs "$name" >&2
  exit 1
}

check() { # path expected
  local got
  got="$(curl -s -o /dev/null -w '%{http_code} %header{x-robots-tag}' -H 'X-Forwarded-For: 192.0.2.1' "http://127.0.0.1:$port$1")"
  if [ "$got" != "$2 noindex, nofollow" ]; then
    fail=1
    printf 'FAIL %s: expected %s with noindex, got %s\n' "$1" "$2" "$got"
  fi
}

# 192.0.2.0/24는 문서용 대역이라 실제 요청이 올 수 없다. 머리말로 속여도 막혀야 한다
gateway 192.0.2.0/24
for path in / /healthz /v1/blogs/x/snapshot /admin/v1/x; do check "$path" 403; done

gateway '0.0.0.0/0 ::/0'
for path in /healthz /readyz /v1/blogs/x/snapshot; do check "$path" 200; done
check / 503

[ "$fail" -eq 0 ] && echo "gateway ok"
exit "$fail"
