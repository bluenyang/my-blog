#!/usr/bin/env bash
# 다음 릴리스 버전을 계산한다.
#
#   script/next-version.sh <major|minor|patch|rc> [version] [suffix]
#
# - version을 주면 bump를 무시하고 그 값을 쓴다 (v 접두사는 있어도 없어도 된다).
# - suffix를 주면 끝에 붙인다: 1.2.0 → 1.2.0-suffix, 1.2.0-rc.1 → 1.2.0-rc.1.suffix
# - 기준 태그는 가장 높은 vX.Y.Z[-pre] 태그. LATEST_TAG 환경변수로 덮어쓸 수 있다(테스트용).
#
# 출력 (GITHUB_OUTPUT 형식, 표준출력):
#   version=1.2.0
#   tag=v1.2.0
#   prerelease=false
#   previous=v1.1.0
set -euo pipefail

bump="${1:?usage: next-version.sh <major|minor|patch|rc> [version] [suffix]}"
explicit="${2:-}"
suffix="${3:-}"

semver='^([0-9]+)\.([0-9]+)\.([0-9]+)(-([0-9A-Za-z.-]+))?$'

latest="${LATEST_TAG-}"
if [ -z "${LATEST_TAG+x}" ]; then
  latest="$(git -c versionsort.suffix=- tag --list 'v[0-9]*' --sort=-v:refname | head -n1 || true)"
fi
latest="${latest:-v0.0.0}"
base="${latest#v}"

[[ "$base" =~ $semver ]] || { echo "error: latest tag '$latest' is not semver" >&2; exit 1; }
major="${BASH_REMATCH[1]}"; minor="${BASH_REMATCH[2]}"; patch="${BASH_REMATCH[3]}"; pre="${BASH_REMATCH[5]}"

if [ -n "$explicit" ]; then
  next="${explicit#v}"
else
  case "$bump" in
    major) next="$((major + 1)).0.0" ;;
    minor) next="${major}.$((minor + 1)).0" ;;
    patch)
      # rc 다음의 patch는 그 rc를 확정한다: 1.2.0-rc.3 → 1.2.0
      if [ -n "$pre" ]; then next="${major}.${minor}.${patch}"; else next="${major}.${minor}.$((patch + 1))"; fi ;;
    rc)
      if [[ "$pre" =~ ^rc\.([0-9]+)$ ]]; then
        next="${major}.${minor}.${patch}-rc.$((BASH_REMATCH[1] + 1))"
      else
        next="${major}.${minor}.$((patch + 1))-rc.1"
      fi ;;
    *) echo "error: bump must be major, minor, patch or rc (got '$bump')" >&2; exit 1 ;;
  esac
fi

if [ -n "$suffix" ]; then
  suffix="${suffix#-}"
  if [[ "$next" == *-* ]]; then next="${next}.${suffix}"; else next="${next}-${suffix}"; fi
fi

[[ "$next" =~ $semver ]] || { echo "error: '$next' is not a valid semver" >&2; exit 1; }

prerelease=false
[[ "$next" == *-* ]] && prerelease=true

echo "version=$next"
echo "tag=v$next"
echo "prerelease=$prerelease"
echo "previous=$latest"
