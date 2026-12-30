#!/usr/bin/env bash
# codex로 headless 코드 리뷰를 받는다. 결과는 .loctx/reviews/ 에 남는다.
#
#   script/review.sh <model> [base]
#     model  1차 gpt-6.3-astra, 2차 gpt-6.2-sol
#     base   비교 기준 (기본: origin/master와의 merge-base)
#
# 추가 지시는 REVIEW_FOCUS 환경변수로 넘긴다 (예: spec의 "특히 볼 곳").
set -euo pipefail

model="${1:?usage: review.sh <model> [base]}"
root="$(git rev-parse --show-toplevel)"
base="${2:-$(git merge-base HEAD origin/master 2>/dev/null || git rev-list --max-parents=0 HEAD | tail -n1)}"

mkdir -p "$root/.loctx/reviews"
out="$root/.loctx/reviews/$(date +%Y%m%d-%H%M)-$(git rev-parse --abbrev-ref HEAD | tr '/' '-')-${model}.md"

prompt="You are reviewing a pull request in this repository. Read AGENTS.md first and treat its rules as the review criteria.
Review the changes from ${base} to HEAD (run: git diff ${base}...HEAD, git log ${base}..HEAD).
Report, in Korean, ranked most severe first:
1. correctness bugs and security problems, with file:line and a concrete failing scenario
2. violations of AGENTS.md rules (boundaries, invariants, conventions)
3. missing tests for changed behaviour
Do not modify any files. If nothing is wrong, say so plainly.
${REVIEW_FOCUS:+Focus also on: ${REVIEW_FOCUS}}"

# 표준 입력이 열려 있으면 codex가 입력을 기다리며 시작하지 않는다
codex exec -m "$model" -s read-only -C "$root" -o "$out" "$prompt" </dev/null >/dev/null
echo "review written: $out"
