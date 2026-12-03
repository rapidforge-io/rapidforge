#!/usr/bin/env bash
# Bumps the version in main.go, commits it, tags it and pushes both.
#
#   ./scripts/release.sh minor          # 0.15.0 -> 0.16.0
#   ./scripts/release.sh patch --yes    # 0.15.0 -> 0.15.1, no prompt
#
# The version always comes from the newest vX.Y.Z tag (fetched first), and the
# value in main.go must match it. That way a release can never be started twice
# from a half-finished bump: if the constant already moved ahead, fix the state
# (or delete the stray bump) instead of silently skipping a version.
#
# Tags are lightweight, like the existing ones. Pushing the tag triggers
# .github/workflows/release.yml, which runs goreleaser.
set -euo pipefail

die() { printf '\033[31merror:\033[0m %s\n' "$*" >&2; exit 1; }
info() { printf '\033[32m%s\033[0m\n' "$*"; }

usage() {
  cat <<'EOF'
usage: scripts/release.sh <major|minor|patch> [--yes]

  major   breaking change       0.15.2 -> 1.0.0
  minor   new functionality     0.15.2 -> 0.16.0
  patch   fixes only            0.15.2 -> 0.15.3

  --yes   skip the confirmation prompt
EOF
}

part="${1:-}"
assume_yes=false
for arg in "$@"; do
  case "$arg" in
    --yes|-y) assume_yes=true ;;
    -h|--help) usage; exit 0 ;;
  esac
done

case "$part" in
  major|minor|patch) ;;
  "") usage >&2; die "missing bump type" ;;
  *) usage >&2; die "unknown bump type: $part" ;;
esac

cd "$(dirname "$0")/.."

command -v git >/dev/null || die "git is not installed"
git rev-parse --git-dir >/dev/null 2>&1 || die "not inside a git repository"

# Local tags are stale in this checkout, always ask the remote first.
git fetch --tags --quiet --force origin

latest_tag="$(git tag -l 'v[0-9]*' --sort=-v:refname | head -n1)"
if [[ -n "$latest_tag" ]]; then
  current="${latest_tag#v}"
else
  current="$(grep -oE '^[[:space:]]*Version[[:space:]]*=[[:space:]]*"[^"]*"' main.go |
    sed -E 's/.*"([^"]*)"/\1/')"
  [[ -n "$current" ]] || die "no vX.Y.Z tag and no Version in main.go"
  info "no tags found, starting from main.go: $current"
fi

[[ "$current" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "cannot parse version: $current"

go_version="$(grep -oE '^[[:space:]]*Version[[:space:]]*=[[:space:]]*"[^"]*"' main.go |
  sed -E 's/.*"([^"]*)"/\1/')"
[[ "$go_version" == "$current" ]] ||
  die "main.go says $go_version but the newest tag is $latest_tag — align them first"

IFS=. read -r major minor patch <<<"$current"
# 10# keeps bash from reading 08 as octal.
case "$part" in
  major) major=$((10#$major + 1)); minor=0; patch=0 ;;
  minor) minor=$((10#$minor + 1)); patch=0 ;;
  patch) patch=$((10#$patch + 1)) ;;
esac
next="$major.$minor.$patch"
tag="v$next"

git rev-parse -q --verify "refs/tags/$tag" >/dev/null && die "tag $tag already exists"

branch="$(git rev-parse --abbrev-ref HEAD)"
[[ "$branch" != "HEAD" ]] || die "detached HEAD, check out a branch first"
[[ -z "$(git status --porcelain)" ]] || die "working tree is not clean, commit or stash first"

printf '\n  %s -> %s   (%s bump)\n  branch: %s\n  commit: chore(release): %s\n  tag:    %s\n\n' \
  "$current" "$next" "$part" "$branch" "$tag" "$tag"

if [[ "$assume_yes" != true ]]; then
  read -r -p "Release $tag and push it? [y/N] " reply
  [[ "$reply" == [yY] || "$reply" == [yY][eE][sS] ]] || { info "aborted"; exit 0; }
fi

go build ./... || die "build failed, nothing was committed"

perl -pi -e "s/^(\s*Version\s*=\s*\")[^\"]*(\")/\${1}$next\${2}/" main.go
grep -qE "Version[[:space:]]*=[[:space:]]*\"$next\"" main.go || die "failed to update Version in main.go"

git add main.go
git commit --quiet -m "chore(release): $tag"
git tag "$tag"

git push --quiet origin "$branch"
git push --quiet origin "$tag"

info "released $tag"
printf '  pushed %s and %s\n  the release workflow builds and publishes from the tag:\n  %s\n' \
  "$branch" "$tag" "$(git remote get-url origin)"
