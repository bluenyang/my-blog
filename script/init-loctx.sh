#!/usr/bin/env bash
# .loctx/ 로컬 컨텍스트 폴더를 만든다. 이 폴더는 통째로 커밋되지 않는다.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
dir="$root/.loctx"

mkdir -p "$dir"/{status,exchange,reports,reviews}
printf '*\n' > "$dir/.gitignore"

if [ ! -f "$dir/README.md" ]; then
  cat > "$dir/README.md" <<'MD'
# .loctx (로컬 전용, 커밋되지 않음)

| 폴더 | 무엇 |
| --- | --- |
| status/ | 지금 상황: 진행 중인 버전과 plan, 막힌 곳. `current.md` 하나를 계속 갱신한다 |
| exchange/ | 서브에이전트나 다른 에이전트와 주고받는 요청, 응답, 중간 결과 |
| reports/ | 테스트 결과, 시나리오 테스트 보고서, 측정 결과 등 공개하지 않는 보고서 |
| reviews/ | codex 리뷰 원문 |

파일 이름은 `YYYYMMDD-HHMM-<slug>.md`.
MD
fi

if [ ! -f "$dir/status/current.md" ]; then
  printf '# 현재 상황\n\n- 버전:\n- plan:\n- 브랜치:\n- 다음 할 일:\n' > "$dir/status/current.md"
fi

echo "ready: $dir"
