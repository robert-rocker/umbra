#!/usr/bin/env bash
# install-hooks.sh — points this clone's git hooks at scripts/hooks.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
git config core.hooksPath scripts/hooks
chmod +x scripts/hooks/*
echo "hooks installed: core.hooksPath=scripts/hooks"
