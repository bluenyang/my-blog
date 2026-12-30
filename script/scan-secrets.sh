#!/usr/bin/env bash
# pre-push 훅: push할 커밋 범위를 trufflehog로 검사한다.
# trufflehog가 없으면 컨테이너 이미지로 실행한다.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

# 원격 기본 브랜치와 갈라진 지점부터 HEAD까지만 본다. 원격이 없으면 전체를 본다.
since=""
if git rev-parse --verify -q origin/master >/dev/null; then
  since="$(git merge-base HEAD origin/master)"
fi

args=(git "file://$root" --branch HEAD --results=verified,unknown --fail --no-update)
[ -n "$since" ] && args+=(--since-commit "$since")

if command -v trufflehog >/dev/null 2>&1; then
  trufflehog "${args[@]}"
elif command -v docker >/dev/null 2>&1; then
  image="ghcr.io/trufflesecurity/trufflehog:${TRUFFLEHOG_VERSION:-3.101.0}"
  # worktree에서는 .git이 공용 git 디렉터리를 가리키는 파일이므로 둘 다 같은 경로로 붙인다
  common="$(cd "$(git rev-parse --git-common-dir)" && pwd)"
  mounts=(-v "$root:$root:ro")
  case "$common" in "$root"/*) ;; *) mounts+=(-v "$common:$common:ro") ;; esac
  docker run --rm "${mounts[@]}" -w "$root" -e HOME=/tmp "$image" "${args[@]}"
else
  echo "trufflehog not found. install it (https://github.com/trufflesecurity/trufflehog) or docker." >&2
  exit 1
fi
