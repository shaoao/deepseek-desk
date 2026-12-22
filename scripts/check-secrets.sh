#!/bin/bash
# Scan staged files (default) or all tracked files (--all) for credential
# material before it reaches git. Prints only file:line:rule, never the value.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
mode="${1:-staged}"
case "$mode" in
  staged) files=$(git diff --cached --name-only --diff-filter=ACM) ;;
  --all|all) files=$(git ls-files) ;;
  *) echo "usage: $0 [--all]" >&2; exit 2 ;;
esac
if [ -z "$files" ]; then
  exit 0
fi

status=0
while IFS= read -r f; do
  [ -z "$f" ] && continue
  case "$f" in
    *.png|*.jpg|*.jpeg|*.gif|*.pdf|*.zip|*.dmg|*.ico|*.icns|*.woff|*.woff2|*.ttf|*.otf|*.db|*.sqlite|go.sum)
      continue ;;
  esac
  if [ "$mode" = "staged" ]; then
    content=$(git show ":$f" 2>/dev/null) || continue
  else
    [ -f "$f" ] || continue
    content=$(cat "$f")
  fi
  out=$(printf '%s\n' "$content" | SECRETCHECK_FILE="$f" perl -ne '
    BEGIN { $file = $ENV{SECRETCHECK_FILE}; }
    my @rules = (
      [q{credential-header}, qr/^\s*(?:set-cookie|cookie|authorization|proxy-authorization|x-api-key)\s*:\s*\S{8,}/i],
      [q{bearer-token}, qr/\bBearer\s+[A-Za-z0-9._~+\/-]{12,}/],
      [q{jwt}, qr/\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{4,}/],
      [q{api-key-sk}, qr/\bsk-[A-Za-z0-9_-]{16,}/],
      [q{session-assignment}, qr/\b(?:sessionid|session_id|ds_session_id|access_token|refresh_token|auth_token|id_token)\s*[=:]\s*(?!excluded\.)["\x27]?[A-Za-z0-9._~%+\/-]{16,}/i],
      [q{private-key}, qr/-----BEGIN [A-Z ]*PRIVATE KEY-----/],
    );
    for my $r (@rules) {
      if (/$r->[1]/) { print "$file:$.:$r->[0]\n"; last; }
    }
  ' ) || true
  if [ -n "$out" ]; then
    printf '%s\n' "$out"
    status=1
  fi
done <<< "$files"

if [ "$status" -ne 0 ]; then
  echo "secret scan failed: remove or redact the flagged lines before committing" >&2
fi
exit "$status"
