#!/usr/bin/env bash
# script/ 의 테스트. 외부 도구 없이 bash만으로 돈다.
set -uo pipefail

root="$(git rev-parse --show-toplevel)"
fail=0
pass=0

check() { # name expected actual
  if [ "$2" == "$3" ]; then pass=$((pass + 1)); else fail=$((fail + 1)); printf 'FAIL %s\n  expected: %s\n  actual:   %s\n' "$1" "$2" "$3"; fi
}

nv() { # latest bump [version] [suffix] -> "version prerelease"
  LATEST_TAG="$1" bash "$root/script/next-version.sh" "$2" "${3:-}" "${4:-}" 2>&1 | awk -F= '/^version=/{v=$2} /^prerelease=/{p=$2} END{print v, p}'
}

check "patch from nothing"      "0.0.1 false"      "$(nv '' patch)"
check "minor"                   "1.3.0 false"      "$(nv v1.2.3 minor)"
check "major"                   "2.0.0 false"      "$(nv v1.2.3 major)"
check "patch"                   "1.2.4 false"      "$(nv v1.2.3 patch)"
check "rc from release"         "1.2.4-rc.1 true"  "$(nv v1.2.3 rc)"
check "rc increments"           "1.2.4-rc.2 true"  "$(nv v1.2.4-rc.1 rc)"
check "patch finalizes rc"      "1.2.4 false"      "$(nv v1.2.4-rc.2 patch)"
check "explicit version"        "3.0.0 false"      "$(nv v1.2.3 patch v3.0.0)"
check "suffix on release"       "1.3.0-beta true"  "$(nv v1.2.3 minor '' beta)"
check "suffix on rc"            "1.2.4-rc.1.hotfix true" "$(nv v1.2.3 rc '' -hotfix)"
check "bad bump fails"          "1" "$(LATEST_TAG=v1.0.0 bash "$root/script/next-version.sh" nope >/dev/null 2>&1; echo $?)"
check "bad explicit fails"      "1" "$(LATEST_TAG=v1.0.0 bash "$root/script/next-version.sh" patch 1.2 >/dev/null 2>&1; echo $?)"

cm() { local f; f="$(mktemp)"; printf '%s\n' "$1" > "$f"; bash "$root/script/check-commit-msg.sh" "$f" >/dev/null 2>&1; echo $?; rm -f "$f"; }

check "commit ok"               "0" "$(cm 'feat(server): add post renderer')"
check "commit ok korean"        "0" "$(cm 'docs: 설치 문서 추가')"
check "commit ok no scope"      "0" "$(cm 'chore: update deps')"
check "commit ok breaking"      "0" "$(cm 'feat(api)!: drop legacy field')"
check "commit merge ok"         "0" "$(cm 'Merge branch x')"
check "commit no type"          "1" "$(cm 'add renderer')"
check "commit unknown type"     "1" "$(cm 'feature: add renderer')"
check "commit uppercase"        "1" "$(cm 'feat: Add renderer')"
check "commit trailing period"  "1" "$(cm 'feat: add renderer.')"

echo "passed: $pass, failed: $fail"
[ "$fail" -eq 0 ]
