#!/usr/bin/env bash
# Tests for scripts/version.sh against throwaway git repositories.
set -euo pipefail
SCRIPT="$(cd "$(dirname "$0")" && pwd)/version.sh"
fail=0
check() { # name expected actual
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: expected [$2] got [$3]"; fail=1; fi
}
repo() {
  local d; d="$(mktemp -d)"
  git -C "$d" init -q -b main
  git -C "$d" config user.name t; git -C "$d" config user.email t@example.com
  mkdir -p "$d/build"; printf 'info:\n  version: "1.0.0" # The application version\n' > "$d/build/config.yml"
  git -C "$d" add -A; git -C "$d" commit -qm "chore: init"
  echo "$d"
}
commit() { git -C "$1" commit -q --allow-empty -m "$2"; }

d=$(repo); commit "$d" "feat: first"
check "first release uses the version in build/config.yml" "1.0.0" "$(cd "$d" && "$SCRIPT" next)"

d=$(repo); git -C "$d" tag v1.0.0; commit "$d" "fix: a bug"
check "fix bumps the patch" "1.0.1" "$(cd "$d" && "$SCRIPT" next)"

d=$(repo); git -C "$d" tag v1.0.0; commit "$d" "fix: a bug"; commit "$d" "feat(ui): a thing"
check "feat bumps the minor" "1.1.0" "$(cd "$d" && "$SCRIPT" next)"

d=$(repo); git -C "$d" tag v1.2.3; commit "$d" "feat!: new format"
check "! bumps the major" "2.0.0" "$(cd "$d" && "$SCRIPT" next)"

d=$(repo); git -C "$d" tag v1.2.3; git -C "$d" commit -q --allow-empty -m "refactor: x" -m "BREAKING CHANGE: gone"
check "BREAKING CHANGE footer bumps the major" "2.0.0" "$(cd "$d" && "$SCRIPT" next)"

d=$(repo); git -C "$d" tag v1.2.3; commit "$d" "docs: readme"; commit "$d" "chore: tidy"; commit "$d" "ci: x"
check "docs/chore/ci alone make no release" "" "$(cd "$d" && "$SCRIPT" next)"

d=$(repo); git -C "$d" tag v1.0.0; commit "$d" "perf(mtp): faster"; commit "$d" "feat: shiny"; commit "$d" "fix: oops"; commit "$d" "docs: words"
notes="$(cd "$d" && "$SCRIPT" notes)"
check "notes group features" "1" "$(grep -c '^- shiny$' <<<"$notes")"
check "notes group fixes" "1" "$(grep -c '^- oops$' <<<"$notes")"
check "notes include perf under speed" "1" "$(grep -c '^- \*\*mtp\*\*: faster$' <<<"$notes")"
check "notes skip docs" "0" "$(grep -c 'words' <<<"$notes" || true)"

d=$(repo)
mkdir -p "$d/build/darwin" "$d/frontend/src/lib"
printf '<key>CFBundleVersion</key>\n            <string>1.0.0</string>\n<key>CFBundleShortVersionString</key>\n            <string>1.0.0</string>\n' > "$d/build/darwin/Info.plist"
printf 'export const APP_VERSION = "1.0.0";\n' > "$d/frontend/src/lib/version.ts"
printf '{\n  "name": "x",\n  "version": "0.0.0"\n}\n' > "$d/frontend/package.json"
(cd "$d" && "$SCRIPT" set 2.3.4)
check "set stamps config.yml" "1" "$(grep -c 'version: "2.3.4"' "$d/build/config.yml")"
check "set stamps Info.plist twice" "2" "$(grep -c '<string>2.3.4</string>' "$d/build/darwin/Info.plist")"
check "set stamps the UI" "1" "$(grep -c 'APP_VERSION = "2.3.4"' "$d/frontend/src/lib/version.ts")"
check "set stamps package.json" "1" "$(grep -c '"version": "2.3.4"' "$d/frontend/package.json")"

exit $fail
