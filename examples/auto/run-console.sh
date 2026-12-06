#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

output="$(printf 'alpha  \r\nbeta\n\r\nomega' | go run ./cmd/plain examples/auto/console.plain)"
expected=$'\033[H\033[2J\033[H\033[2JP 42 TrueL None\nW\nprompt-one:prompt-three:prompt-four:PASS: Console (9 checks)'

if [[ "$output" != "$expected" ]]; then
    printf 'Console output mismatch\nExpected: %q\nActual:   %q\n' "$expected" "$output" >&2
    exit 1
fi

printf 'PASS: Console output and piped input\n'
