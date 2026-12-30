#!/usr/bin/env bash
# script/model.sh 의 테스트. Docker가 필요하고 1분쯤 걸리므로 run.sh와 따로 돌린다.
# 깨진 모델은 정상 모델(test/fixtures/model)을 임시 폴더에 복사해 만든다.
set -uo pipefail

root="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
fixture="$root/test/fixtures/model"
tmp="$(mktemp -d)" || exit 1
trap 'rm -rf "$tmp"' EXIT
fail=0
pass=0
rc=0
output=""

check() { # name expected actual
  if [ "$2" == "$3" ]; then
    pass=$((pass + 1))
  else
    fail=$((fail + 1))
    printf 'FAIL %s\n  expected: %s\n  actual:   %s\n  last output:\n%s\n' "$1" "$2" "$3" "$output"
  fi
}

has() { # name text: 마지막 출력에 text가 있어야 한다
  local found=no
  case "$output" in *"$2"*) found=yes ;; esac
  check "$1 (prints '$2')" yes "$found"
}

fresh() { # 정상 모델의 새 복사본을 model에 둔다
  model="$(mktemp -d "$tmp/XXXXXX")"
  cp "$fixture"/*.sysml "$fixture"/*.txt "$model/"
}

run() { # args... -> rc, output
  output="$(MODEL_DIR="$model" bash "$root/script/model.sh" "$@" 2>&1)"
  rc=$?
}

same() { # a b -> yes | no
  if diff -r "$1" "$2" >/dev/null 2>&1; then echo yes; else echo no; fi
}

# 저장소에 실행 권한이 있어야 문서와 CI의 명령이 그대로 된다
check "scripts are executable in git" "" "$(git -C "$root" ls-files -s 'script/*.sh' | awk '$1 != "100755" {print $4}')"

# 사용법
fresh
run;                 check "no command" 2 "$rc"
run nope;            check "unknown command" 2 "$rc"
run check --check;   check "check with option" 2 "$rc"
run render --nope;   check "render with unknown option" 2 "$rc"
run render --check extra; check "extra argument" 2 "$rc"
run check "" extra;  check "extra argument after empty option" 2 "$rc"

# check: 정상 모델
run check
check "valid model" 0 "$rc"
has "valid model" "model ok"

# check: 모델 오류
sed -i 's/warehouse : Warehouse;/warehouse : NoSuchType;/' "$model/system.sysml"
line="$(grep -n NoSuchType "$model/system.sysml" | cut -d: -f1)"
run check
check "unresolved type" 1 "$rc"
has "unresolved type" "system.sysml:$line:"
has "unresolved type" "NoSuchType"

fresh
sed -i '$d' "$model/system.sysml" # 마지막 닫는 괄호를 지운다
run check
check "syntax error" 1 "$rc"
has "syntax error" "system.sysml:"

# 읽을 수 없는 폴더의 파일을 없는 것으로 치지 않는다
fresh
rm "$model"/*.sysml
: > "$model/order.txt"
mkdir -m 000 "$model/locked"
run check
check "unreadable directory" 1 "$rc"
chmod 755 "$model/locked"

# 필수 파일
fresh
rm "$model/views.txt"
run render
check "missing views.txt" 1 "$rc"
rm "$model/order.txt"
run check
check "missing order.txt" 1 "$rc"

# check: order.txt
fresh
printf 'system.sysml\nparts.sysml\n' > "$model/order.txt"
run check
check "wrong order" 1 "$rc"
has "wrong order" "system.sysml:"

fresh
echo 'package ShopExtra;' > "$model/extra.sysml"
run check
check "file missing from order.txt" 1 "$rc"
has "file missing from order.txt" "> extra.sysml"

fresh
echo 'gone.sysml' >> "$model/order.txt"
run check
check "order.txt entry without file" 1 "$rc"
has "order.txt entry without file" "< gone.sysml"

# 빈 모델
fresh
rm "$model"/*.sysml
echo '# 아직 없음' > "$model/order.txt"
run check
check "empty model" 0 "$rc"

# render: 경로에 공백이 있는 폴더에서 확인한다
model="$tmp/with space/my model"
mkdir -p "$model"
cp "$fixture"/*.sysml "$fixture"/*.txt "$model/"
run check
check "check in path with space" 0 "$rc"
run render --check
check "render --check without diagrams" 1 "$rc"
run render
check "render in path with space" 0 "$rc"
check "rendered files" "order-states.svg parts.svg shop.svg" "$(cd "$model/diagrams" && echo *)"

expect() { # svg text: 모델의 이름이 그림에 있어야 한다. 빈 그림이나 오류 그림을 잡는다
  check "$1 contains '$2'" yes "$(grep -qF -- "$2" "$model/diagrams/$1" && echo yes || echo no)"
}
expect shop.svg "storefront: Storefront"
expect shop.svg "warehouse: Warehouse"
expect shop.svg "<path" # 포트 사이의 연결선
expect order-states.svg "OrderStates"
expect order-states.svg "pending"
expect order-states.svg "shipped"
expect parts.svg "OrderPort"
expect parts.svg "가게 모델의 부품을 정의한다"
check "no element ids" "" "$(grep -rl psysml "$model/diagrams")"
check "files owned by current user" "$(id -u):$(id -g)" "$(find "$model/diagrams" -printf '%U:%G\n' | sort -u)"

# render: 다시 만들어도 같다
good="$tmp/good"
cp -R "$model/diagrams" "$good"
run render
check "second render" 0 "$rc"
check "second render is identical" yes "$(same "$good" "$model/diagrams")"

restore() { rm -rf "$model/diagrams"; cp -R "$good" "$model/diagrams"; }

# CPU가 하나뿐인 머신에서도 같은 그림이 나온다 (CI와 로컬의 CPU 개수가 다르다)
mkdir -m 777 "$tmp/one-cpu"
docker run --rm --network none --cpuset-cpus 0 -v "$model:/work/model:ro" -v "$tmp/one-cpu:/work/out" \
  "$(bash "$root/script/model.sh" image)" render model out
check "same diagrams with one cpu" yes "$(same "$model/diagrams" "$tmp/one-cpu")"

# render --check
run render --check
check "fresh diagrams" 0 "$rc"
echo '<!-- edited -->' >> "$model/diagrams/shop.svg"
run render --check
check "edited diagram" 1 "$rc"
has "edited diagram" "out of date"
restore
rm "$model/diagrams/shop.svg"
run render --check
check "removed diagram" 1 "$rc"
has "removed diagram" "out of date"
restore
cp "$model/diagrams/shop.svg" "$model/diagrams/extra.svg"
run render --check
check "extra diagram" 1 "$rc"
has "extra diagram" "out of date"
restore

# views.txt 오류: 정상인 줄이 있어도 기존 그림을 건드리지 않는다.
# 모델도 바꿔서, 일부만 새로 쓰였다면 그림이 달라지게 한다
sed -i 's/warehouse/depot/g' "$model/system.sysml"
echo 'broken TREE ShopSystem::nope' >> "$model/views.txt"
run render
check "unresolved element in views.txt" 1 "$rc"
has "unresolved element in views.txt" "ShopSystem::nope"
check "unresolved element keeps diagrams" yes "$(same "$good" "$model/diagrams")"

cp "$fixture/views.txt" "$model/views.txt"
echo 'broken BOGUS ShopSystem::shop' >> "$model/views.txt"
run render
check "invalid view kind" 1 "$rc"
has "invalid view kind" "BOGUS"
check "invalid view kind keeps diagrams" yes "$(same "$good" "$model/diagrams")"

# views.txt에서 뺀 그림은 지워지고, 바뀐 모델은 반영된다
grep -v '^parts ' "$fixture/views.txt" > "$model/views.txt"
run render
check "render after removing a view" 0 "$rc"
check "removed view is deleted" "order-states.svg shop.svg" "$(cd "$model/diagrams" && echo *)"
expect shop.svg "depot: Warehouse"

# 복사에 실패하면 실패로 끝나고 기존 그림이 남는다
keep="$tmp/keep"
cp -R "$model/diagrams" "$keep"
mkdir "$tmp/bin"
printf '#!/bin/sh\nexit 1\n' > "$tmp/bin/cp"
chmod +x "$tmp/bin/cp"
output="$(PATH="$tmp/bin:$PATH" MODEL_DIR="$model" bash "$root/script/model.sh" render 2>&1)"
check "failed copy" 1 "$?"
check "failed copy keeps diagrams" yes "$(same "$keep" "$model/diagrams")"
check "failed copy leaves nothing behind" "" "$(find "$model" -name '.diagrams.*')"

# 마지막 교체에 실패하면 되돌린다
rm "$tmp/bin/cp"
# shellcheck disable=SC2016 # $1과 $@는 대역 스크립트 안에서 풀린다
printf '#!/bin/sh\ncase "$1" in */new) exit 1 ;; esac\nexec /bin/mv "$@"\n' > "$tmp/bin/mv"
chmod +x "$tmp/bin/mv"
output="$(PATH="$tmp/bin:$PATH" MODEL_DIR="$model" bash "$root/script/model.sh" render 2>&1)"
check "failed swap" 1 "$?"
check "failed swap restores diagrams" yes "$(same "$keep" "$model/diagrams")"
check "failed swap leaves nothing behind" "" "$(find "$model" -name '.diagrams.*')"

# 요소 뒤에는 스타일을 적을 수 있고, 모르는 스타일은 실패한다
cp "$fixture/views.txt" "$model/views.txt"
sed -i 's/^\(shop .*\)$/\1 LR/' "$model/views.txt"
run render
check "view with a style" 0 "$rc"
check "style changes the diagram" no "$(same "$keep/shop.svg" "$model/diagrams/shop.svg")"
sed -i 's/ LR$/ NOSUCHSTYLE/' "$model/views.txt"
run render
check "unknown style" 1 "$rc"
has "unknown style" "NOSUCHSTYLE"
cp "$fixture/views.txt" "$model/views.txt"

# 요소가 너무 많으면 일부만 그려진 그림을 성공으로 치지 않는다
{ echo 'package ShopHuge {'; for i in $(seq 1100); do echo "  part def P$i;"; done; echo '}'; } > "$model/huge.sysml"
echo huge.sysml >> "$model/order.txt"
echo 'huge TREE ShopHuge' >> "$model/views.txt"
run render
check "too many elements" 1 "$rc"
has "too many elements" "split the view"
rm "$model/huge.sysml"
cp "$fixture/order.txt" "$model/order.txt"
cp "$fixture/views.txt" "$model/views.txt"

# views.txt의 이름이 겹치면 한쪽이 조용히 사라지므로 실패한다
echo 'shop TREE ShopParts' >> "$model/views.txt"
run render
check "duplicate view name" 1 "$rc"
has "duplicate view name" "duplicate names in views.txt: shop"

# 모델을 비워도 남은 그림을 알아챈다
rm "$model"/*.sysml
: > "$model/order.txt"
: > "$model/views.txt"
run render --check
check "stale diagrams of an empty model" 1 "$rc"
run render
check "render an empty model" 0 "$rc"
check "render an empty model clears diagrams" "" "$(ls -A "$model/diagrams")"
rmdir "$model/diagrams"
run render --check
check "empty model without diagrams" 0 "$rc"

echo "passed: $pass, failed: $fail"
[ "$fail" -eq 0 ]
