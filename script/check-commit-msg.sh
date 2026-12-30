#!/usr/bin/env bash
# commit-msg 훅: Conventional Commits 형식을 검사한다.
#   script/check-commit-msg.sh <commit-msg-file>
set -euo pipefail

file="${1:?usage: check-commit-msg.sh <file>}"
subject="$(grep -v '^#' "$file" | head -n1)"

# git이 만드는 메시지는 통과시킨다
case "$subject" in
  "Merge "* | "Revert \""* | "fixup! "* | "squash! "* | "amend! "*) exit 0 ;;
esac

types='feat|fix|docs|chore|ci|build|refactor|test|perf|style|revert'
pattern="^(${types})(\([a-z0-9/_.-]+\))?!?: [^A-Z].*[^.]$"

if ! [[ "$subject" =~ $pattern ]]; then
  cat >&2 <<MSG
commit message does not follow Conventional Commits:
  $subject

expected: <type>(<scope>): <subject>
  type    ${types//|/ }
  subject starts lowercase, imperative, no trailing period
example: feat(server): add post renderer
MSG
  exit 1
fi

if [ "${#subject}" -gt 100 ]; then
  echo "commit subject is longer than 100 characters (${#subject})" >&2
  exit 1
fi
