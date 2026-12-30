#!/usr/bin/env bash
# SysML v2 모델을 검증하고 그림을 만든다. Docker가 필요하다.
#
#   script/model.sh check            모든 .sysml을 읽어 오류가 있으면 실패한다
#   script/model.sh render           diagrams/*.svg를 다시 만든다
#   script/model.sh render --check   커밋된 그림이 최신이 아니면 실패한다
#   script/model.sh image            도구 이미지 이름을 출력한다 (CI 캐시용)
#
# 모델 폴더는 MODEL_DIR로 바꿀 수 있다 (기본 docs/model).
set -euo pipefail

root="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
tool="$root/script/model"
command="${1:-}"
option="${2:-}"

usage() { echo "usage: model.sh check | render [--check] | image" >&2; exit 2; }

# 도구가 바뀌면 이름도 바뀌므로 오래된 이미지를 쓰지 않는다
image="blog-model:$(cat "$tool/Containerfile" "$tool/Model.java" | sha256sum | cut -c1-12)"

[ $# -le 2 ] || usage
case "$command $option" in
  "image ") echo "$image"; exit 0 ;;
  "check " | "render " | "render --check") ;;
  *) usage ;;
esac

model="$(cd "${MODEL_DIR:-$root/docs/model}" && pwd)"
order="$model/order.txt"
[ -f "$order" ] || { echo "missing $order" >&2; exit 1; }

entries() { sed -e 's/[[:space:]]*$//' -e '/^[[:space:]]*\(#\|$\)/d' "$1"; }

# order.txt와 실제 파일이 정확히 같아야 한다. 빠진 파일이 검사 없이 넘어가지 않게 한다
# 목록을 먼저 변수에 담는다. <( ) 안에서 난 실패는 보이지 않는다
listed="$(entries "$order" | sort)"
found="$(cd "$model" && find . -name '*.sysml' | sed 's|^\./||' | sort)"
if ! diff <(echo "$listed") <(echo "$found") >&2; then
  echo "order.txt does not match the .sysml files (< order.txt, > files)" >&2
  exit 1
fi
if [ "$command" = check ] && [ -z "$listed" ]; then
  echo "no .sysml files in $model"
  exit 0
fi

if ! docker image inspect "$image" >/dev/null 2>&1; then
  echo "building $image" >&2
  docker build -q -t "$image" -f "$tool/Containerfile" "$root" >/dev/null
fi

run() {
  docker run --rm --network none --user "$(id -u):$(id -g)" -v "$model:/work/model:ro" "$@"
}

if [ "$command" = check ]; then
  run "$image" check model
  echo "model ok"
  exit 0
fi

[ -f "$model/views.txt" ] || { echo "missing $model/views.txt" >&2; exit 1; }
duplicates="$(entries "$model/views.txt" | awk '{print $1}' | sort | uniq -d)"
if [ -n "$duplicates" ]; then
  echo "duplicate names in views.txt: $duplicates" >&2
  exit 1
fi
# 컨테이너의 사용자가 호스트에서 누구로 보이는지는 Docker 설정(rootless, userns-remap)마다 다르다.
# 그래서 나만 볼 수 있는 폴더 안에 누구나 쓸 수 있는 폴더를 두고, 결과는 복사해서 쓴다
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
out="$work/out"
mkdir "$out" "$work/none"
chmod 777 "$out"
run -v "$out:/work/out" "$image" render model out

if [ "$option" = --check ]; then
  # git은 빈 폴더를 담지 않으므로 diagrams/가 없으면 빈 폴더로 본다
  committed="$model/diagrams"
  [ -d "$committed" ] || committed="$work/none"
  if ! diff -rq "$committed" "$out" >&2; then
    echo "diagrams are out of date. run: script/model.sh render" >&2
    exit 1
  fi
  echo "diagrams up to date"
  exit 0
fi

# 옆에 다 복사한 뒤 이름만 바꾼다. 실패하면 되돌린다. views.txt에서 뺀 그림은 지워진다
staging="$(mktemp -d "$model/.diagrams.XXXXXX")"
trap 'rm -rf "$work" "$staging"' EXIT
mkdir "$staging/new"
cp -R "$out/." "$staging/new/"
chmod 755 "$staging/new"
if [ -d "$model/diagrams" ]; then mv "$model/diagrams" "$staging/old"; fi
if ! mv "$staging/new" "$model/diagrams"; then
  if [ -d "$staging/old" ] && ! mv "$staging/old" "$model/diagrams"; then
    trap 'rm -rf "$work"' EXIT
    echo "previous diagrams are in $staging/old" >&2
  fi
  echo "failed to replace diagrams" >&2
  exit 1
fi
echo "rendered to $model/diagrams"
