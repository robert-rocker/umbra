# shellcheck shell=bash
# privacy.sh — the patterns of "Privacy by structure" (bootstrapper/docs/philosophy.md), one copy for
# scripts/test-privacy.sh (every tracked file) and scripts/hooks/pre-commit (what is staged).
# Sourced, not run.

# Home paths: anything under /home or /Users that is not a placeholder or a test user (tester in the
# containers, umbra in the WSL gates and Go fixtures).
# shellcheck disable=SC2034 # used by the scripts that source this file
UM_PRIVACY_HOME_RE='(?<![\w.-])/(?:home|Users)/(?!tester\b|umbra\b|user\b|you\b|me\b|runner\b|USER\b|linuxbrew\b|[<$\{\\*%.]|"|\x27|\s|$)[A-Za-z][\w.-]*'

# E-mail addresses outside the documented placeholders, bots and upstream authors in vendored headers.
# shellcheck disable=SC2034
UM_PRIVACY_EMAIL_RE='\b[A-Za-z0-9._%+-]+@(?!(?:users\.)?noreply\.(?:github|anthropic)\.com\b|example\.(?:com|org|net)\b|localhost\b|invalid\b|github\.com\b|[\w.-]*\.(?:test|local|internal)\b)[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.(?:com|net|org|io|dev|me|ca|es|mx|co|ai|app|email|mail)\b'

# Files the e-mail scan leaves out, as basename globs.
# shellcheck disable=SC2034
UM_PRIVACY_EMAIL_SKIP=(go.sum '*.svg' '*.tmTheme' LICENSE)

# privacy_email_skipped <path>: true when the e-mail scan leaves this file out.
privacy_email_skipped() {
  local pat base=${1##*/}
  for pat in "${UM_PRIVACY_EMAIL_SKIP[@]}"; do
    # shellcheck disable=SC2053 # $pat is a glob on purpose
    [[ $base == $pat ]] && return 0
  done
  return 1
}

# privacy_lines <regex>: the line numbers on stdin that match, one per line (rg, or grep -P).
privacy_lines() {
  if command -v rg >/dev/null; then
    { rg --no-messages -n -o -P -- "$1" || true; } | cut -d: -f1 | sort -un
  else
    { grep -nIoP -- "$1" || true; } | cut -d: -f1 | sort -un
  fi
}
