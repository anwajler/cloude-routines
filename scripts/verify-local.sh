#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(CDPATH= cd "$(dirname "$0")" && pwd)"
ROOT="$(CDPATH= cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=scripts/project-env.sh
source "$ROOT/scripts/project-env.sh"

require_file() {
  if [ ! -x "$1" ]; then
    echo "Missing executable: $1" >&2
    echo "Run: scripts/bootstrap-local-env.sh" >&2
    exit 1
  fi
}

require_file "$CLOUDE_ROUTINES_GO_ROOT/bin/go"
require_file "$CLOUDE_ROUTINES_NODE_ROOT/bin/node"
require_file "$CLOUDE_ROUTINES_NODE_ROOT/bin/npm"

if ! go version | grep -q "go${GO_VERSION}"; then
  echo "Wrong Go version on PATH: $(go version)" >&2
  exit 1
fi

if [ "$(node -p 'process.versions.node')" != "$NODE_VERSION" ]; then
  echo "Wrong Node version on PATH: $(node -p 'process.versions.node')" >&2
  exit 1
fi

if [ "$(node -p 'typeof File')" != "function" ]; then
  echo "Node runtime does not provide global File; frontend tests will be invalid." >&2
  exit 1
fi

cd "$ROOT"

echo "== Toolchain =="
go version
node -v
npm -v

echo "== Formatting =="
GOFMT_FILES="$({
  git diff --name-only -- '*.go'
  git ls-files --others --exclude-standard '*.go'
} | sort -u)"
if [ -n "$GOFMT_FILES" ]; then
  UNFORMATTED="$(printf '%s\n' "$GOFMT_FILES" | xargs gofmt -l)"
  if [ -n "$UNFORMATTED" ]; then
    echo "$UNFORMATTED"
    echo "Changed Go files need gofmt." >&2
    exit 1
  fi
else
  echo "No changed Go files to format-check."
fi

echo "== Backend =="
go generate ./internal/readme/
go test -race -count=1 -timeout 90s ./...

echo "== Frontend dependencies =="
(cd app && npm ci)

echo "== Frontend tests =="
(cd app && npm test)

echo "== Frontend typecheck =="
(cd app && npm run typecheck)

echo "== Frontend build =="
(cd app && npm run build)

echo "== Git whitespace =="
git diff --check

echo "verify-local passed"
