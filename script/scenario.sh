#!/usr/bin/env bash
# Gemini(agy)로 시나리오/기능 테스트를 돌린다. 결과는 .loctx/reports/ 에 남는다.
#
#   script/scenario.sh <scenario-file>
#     scenario-file  test/scenarios/*.md (대상 URL, 절차, 기대 결과)
#
# 대상 서버(로컬 server/web 또는 스테이징)는 미리 띄워 둔다.
set -euo pipefail

scenario="${1:?usage: scenario.sh <scenario-file>}"
root="$(git rev-parse --show-toplevel)"
[ -f "$scenario" ] || { echo "no such scenario: $scenario" >&2; exit 1; }

mkdir -p "$root/.loctx/reports"
out="$root/.loctx/reports/$(date +%Y%m%d-%H%M)-scenario-$(basename "$scenario" .md).md"

prompt="Run the functional test scenario below against the running service. Follow each step, observe the actual result, and compare it with the expected result.
Do not modify repository files. Report in Korean as a table: step, expected, actual, pass/fail, then a list of defects with reproduction steps.

$(cat "$scenario")"

agy -p "$prompt" --mode auto ${SCENARIO_MODEL:+--model "$SCENARIO_MODEL"} </dev/null > "$out"
# 권한이 없어 아무것도 못 해도 agy는 0으로 끝난다
[ -s "$out" ] || { rm -f "$out"; echo "agy wrote no report" >&2; exit 1; }
echo "report written: $out"
