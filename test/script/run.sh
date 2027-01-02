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

# 모델: 요구사항과 그것을 맡는 요소가 정해 둔 목록과 정확히 같다. 하나만 빠져도 알아챈다
satisfied() { # model-dir -> "요구사항 요소" 목록
  sed -nE 's/^ *satisfy requirement [A-Za-z]+ : ([A-Za-z:]+) by ([A-Za-z.]+);.*/\1 \2/p' "$1/satisfaction.sysml" | sort
}
defined() { # model-dir -> "패키지::요구사항" 목록
  awk '/^  package /{p=$2} /^ *requirement def /{print p "::" $3}' "$1/requirements.sysml" | sort
}
expected="$root/test/fixtures/model-requirements.txt"
check "requirements and responsible parts" "$(grep -v '^#' "$expected" | sort)" "$(satisfied "$root/docs/model")"
check "every requirement is satisfied" "$(defined "$root/docs/model")" "$(satisfied "$root/docs/model" | cut -d' ' -f1 | uniq)"
check "every invariant has a requirement" "$(grep -oE '^### 5\.[0-9]+' "$root/AGENTS.md" | grep -oE '5\.[0-9]+' | sort -u)" \
  "$(grep -ohE 'AGENTS 5\.[0-9]+' "$root/docs/model/requirements.sysml" | grep -oE '5\.[0-9]+' | sort -u)"

# 화면 명세가 쓰는 데이터가 모델에 있다
check "screen data is in the model" 0 "$(node "$root/test/script/screens.mjs" >&2; echo $?)"
broken="$(mktemp -d)"
# shellcheck disable=SC2016 # 백틱은 마크다운이다
printf '`PostSummary.nope`\n' > "$broken/a.md"
check "unknown field is found" 1 "$(node "$root/test/script/screens.mjs" "$broken" 2>/dev/null; echo $?)"
# shellcheck disable=SC2016
printf '`Post.contentMd`\n' > "$broken/a.md"
check "internal data is found" 1 "$(node "$root/test/script/screens.mjs" "$broken" 2>/dev/null; echo $?)"
# shellcheck disable=SC2016
printf '`PostListResponse.totalCount`\n' > "$broken/a.md"
check "data outside the snapshot is found" 1 "$(node "$root/test/script/screens.mjs" "$broken" 2>/dev/null; echo $?)"
# shellcheck disable=SC2016
printf '`PostDetail.title`\n' > "$broken/a.md"
check "inherited field is accepted" 0 "$(node "$root/test/script/screens.mjs" "$broken" 2>/dev/null; echo $?)"
# shellcheck disable=SC2016
printf '`SiteSnapshot.posts.cover`\n' > "$broken/a.md"
check "nested name is rejected" 1 "$(node "$root/test/script/screens.mjs" "$broken" 2>/dev/null; echo $?)"
# shellcheck disable=SC2016
printf '`WebhookDelivery.signature`\n' > "$broken/a.md"
check "unreachable item is found" 1 "$(node "$root/test/script/screens.mjs" "$broken" 2>/dev/null; echo $?)"
rm -rf "$broken"

# agy는 아무것도 못 해도 0으로 끝난다
fake="$(mktemp -d)"
printf '#!/bin/sh\n' > "$fake/agy" && chmod +x "$fake/agy"
check "empty scenario run fails" 1 "$(cd "$root" && PATH="$fake:$PATH" script/scenario.sh test/scenarios/_template.md >/dev/null 2>&1; echo $?)"
rm -rf "$fake"

# 가져온 글을 지금 사이트와 비교하는 도구
check "rendered posts are compared" 0 "$(node "$root/test/script/compare-render.mjs" >&2; echo $?)"

echo "passed: $pass, failed: $fail"
[ "$fail" -eq 0 ]
