#!/usr/bin/env bash
# Release versioning from Conventional Commits.
#
#   scripts/version.sh next          print the next version, or nothing if there is nothing to release
#   scripts/version.sh notes         print release notes (Markdown) for commits since the last tag
#   scripts/version.sh set X.Y.Z     stamp X.Y.Z into the app (config, Info.plist, UI, package.json)
#
# Rules: "feat!:" or a "BREAKING CHANGE" footer → major; "feat:" → minor; "fix:" or "perf:" → patch;
# anything else (docs, chore, ci, style, test, refactor…) on its own → no release. With no "v*" tag
# yet, the first release is the version already in build/config.yml.
set -euo pipefail

last_tag() { git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || true; }

config_version() {
  sed -n 's/^[[:space:]]*version: "\([0-9][0-9.]*\)".*application version.*/\1/p' build/config.yml | head -1
}

cmd_next() {
  local tag; tag="$(last_tag)"
  if [[ -z "$tag" ]]; then config_version; return; fi
  local log; log="$(git log --format='%s%n%b' "$tag..HEAD")"
  local bump=""
  if grep -qE '^[a-z]+(\([^)]*\))?!:' <<<"$log" || grep -q 'BREAKING CHANGE' <<<"$log"; then bump=major
  elif grep -qE '^feat(\([^)]*\))?:' <<<"$log"; then bump=minor
  elif grep -qE '^(fix|perf)(\([^)]*\))?:' <<<"$log"; then bump=patch
  fi
  [[ -z "$bump" ]] && return 0
  local v="${tag#v}" major minor patch
  IFS=. read -r major minor patch <<<"$v"
  case "$bump" in
    major) echo "$((major + 1)).0.0" ;;
    minor) echo "$major.$((minor + 1)).0" ;;
    patch) echo "$major.$minor.$((patch + 1))" ;;
  esac
}

# section <type-regex> <title>: one bullet per matching commit subject, "**scope**: text" when scoped.
section() {
  local lines
  lines="$(git log --format='%s' $(range) | sed -nE "s/^($1)(\(([^)]*)\))?!?: (.*)$/\3|\4/p")"
  [[ -z "$lines" ]] && return 0
  printf '### %s\n\n' "$2"
  while IFS='|' read -r scope text; do
    if [[ -n "$scope" ]]; then printf -- '- **%s**: %s\n' "$scope" "$text"; else printf -- '- %s\n' "$text"; fi
  done <<<"$lines"
  printf '\n'
}

range() { local tag; tag="$(last_tag)"; [[ -n "$tag" ]] && echo "$tag..HEAD" || echo "HEAD"; }

cmd_notes() {
  section 'feat' '✨ Features'
  section 'fix' '🐛 Fixes'
  section 'perf' '⚡ Speed'
}

cmd_set() {
  local v="$1"
  [[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "not a version: $v" >&2; exit 2; }
  if [[ -f build/config.yml ]]; then
    perl -pi -e 's/^(\s*version: )"[^"]*"(.*application version)/$1"'"$v"'"$2/' build/config.yml
  fi
  for f in build/darwin/Info.plist build/darwin/Info.dev.plist; do
    [[ -f "$f" ]] && perl -0pi -e 's#(<key>CFBundle(?:Short)?Version(?:String)?</key>\s*<string>)[^<]*#${1}'"$v"'#g' "$f"
  done
  [[ -f frontend/src/lib/version.ts ]] && perl -pi -e 's/(APP_VERSION = ")[^"]*"/${1}'"$v"'"/' frontend/src/lib/version.ts
  [[ -f frontend/package.json ]] && perl -0pi -e 's/("version":\s*")[^"]*"/${1}'"$v"'"/' frontend/package.json
  return 0
}

case "${1:-}" in
  next) cmd_next ;;
  notes) cmd_notes ;;
  set) cmd_set "${2:?usage: version.sh set X.Y.Z}" ;;
  *) echo "usage: $0 next | notes | set X.Y.Z" >&2; exit 2 ;;
esac
