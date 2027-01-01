#!/usr/bin/env bash
# 읽기 API 계약(apps/server/api/openapi.yaml)이 올바른 OpenAPI 문서인지 검사한다. Docker가 필요하다.
#
#   script/openapi.sh [폴더]   폴더 안의 openapi.yaml을 검사한다
set -euo pipefail

image="redocly/cli:2.99.0"
api="$(cd "${1:-$(dirname "${BASH_SOURCE[0]}")/../apps/server/api}" && pwd)"

docker run --rm --network none --env REDOCLY_TELEMETRY=off \
  -v "$api:/spec:ro" "$image" lint openapi.yaml
