#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
test_root="$(mktemp -d "${TMPDIR:-/tmp}/bosapi-install-test.XXXXXX")"
trap 'rm -rf "$test_root"' EXIT

bash -n "$repo_root/install.sh"

mkdir -p "$test_root/repo/deploy" "$test_root/bin" "$test_root/no-docker-bin"
cp "$repo_root/install.sh" "$test_root/repo/install.sh"
chmod +x "$test_root/repo/install.sh"

cat > "$test_root/repo/deploy/stack.sh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" > "$STACK_CALL_LOG"
EOF
chmod +x "$test_root/repo/deploy/stack.sh"

# Help output succeeds without Docker.
"$test_root/repo/install.sh" --help | grep -q 'Usage: ./install.sh'

# Missing Docker fails cleanly in non-interactive mode with guidance.
for tool in bash dirname uname grep; do
  ln -s "$(command -v "$tool")" "$test_root/no-docker-bin/$tool"
done
if PATH="$test_root/no-docker-bin" BOS_NONINTERACTIVE=1 "$test_root/repo/install.sh" > "$test_root/no-docker.log" 2>&1; then
  printf 'install.sh must fail when Docker is missing\n' >&2
  exit 1
fi
grep -qi 'Docker is not installed' "$test_root/no-docker.log"

# Healthy Docker delegates to deploy/stack.sh up --source.
cat > "$test_root/bin/docker" <<'EOF'
#!/bin/sh
case "$*" in
  info|'compose version') exit 0 ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$test_root/bin/docker"

export STACK_CALL_LOG="$test_root/stack-call.log"
PATH="$test_root/bin:$PATH" "$test_root/repo/install.sh"
grep -Fxq 'up --source' "$STACK_CALL_LOG"

printf 'PASS: install.sh Docker bootstrap and delegation checks\n'
