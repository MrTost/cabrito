#!/usr/bin/env bash
# Deploys main to the QA box via git-push-to-deploy, per docs/ROADMAP.md
# ("QA deployment" section). Backend-only (frontend is parked).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$REPO_ROOT"

QA_REMOTE_URL="cabrito-qa:cabrito.git"
HEALTH_URL="http://cabrito.ca.devknows.com:8080/api/live/playlist.m3u8"

BRANCH="$(git rev-parse --abbrev-ref HEAD)"
if [[ "$BRANCH" != "main" ]]; then
  echo "Refusing to deploy: currently on branch '$BRANCH', not 'main' (everything ships from main)." >&2
  exit 1
fi

if [[ -n "$(git status --porcelain --untracked-files=no)" ]]; then
  echo "Refusing to deploy: uncommitted changes in tracked files. Commit or stash first:" >&2
  git status --short --untracked-files=no
  exit 1
fi

if ! git remote get-url qa >/dev/null 2>&1; then
  echo "Adding 'qa' remote ($QA_REMOTE_URL)..."
  git remote add qa "$QA_REMOTE_URL"
fi

echo "Pushing main to qa..."
git push qa main

echo
echo "Push complete. On the box, the bare repo's post-receive hook checks out main,"
echo "rebuilds the binary, and cabrito.path/cabrito-restart.service restart cabrito.service"
echo "automatically. Waiting for it to come back up..."

for i in $(seq 1 30); do
  if curl -sf -o /dev/null "$HEALTH_URL"; then
    echo "QA is responding at $HEALTH_URL"
    exit 0
  fi
  sleep 2
done

echo "Warning: QA did not respond at $HEALTH_URL within 60s." >&2
echo "Check it manually: ssh cabrito-qa 'systemctl status cabrito.service'" >&2
exit 1
