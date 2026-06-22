#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(CDPATH= cd "$(dirname "$0")" && pwd)"
ROOT="$(CDPATH= cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=scripts/project-env.sh
source "$ROOT/scripts/project-env.sh"

mkdir -p "$CLOUDE_ROUTINES_TOOLCHAIN_DIR"

download() {
  local url="$1"
  local output="$2"

  echo "Downloading $url"
  curl -fL --progress-bar "$url" -o "$output"
}

install_go() {
  if [ -x "$CLOUDE_ROUTINES_GO_ROOT/bin/go" ] && "$CLOUDE_ROUTINES_GO_ROOT/bin/go" version | grep -q "go${GO_VERSION}"; then
    echo "Go ${GO_VERSION} already installed at $CLOUDE_ROUTINES_GO_ROOT"
    return
  fi

  local archive
  local tmp_dir
  local url

  archive="$CLOUDE_ROUTINES_TOOLCHAIN_DIR/go${GO_VERSION}.${CLOUDE_ROUTINES_GO_OS}-${CLOUDE_ROUTINES_GO_ARCH}.tar.gz"
  tmp_dir="$(mktemp -d "$CLOUDE_ROUTINES_TOOLCHAIN_DIR/.go.XXXXXX")"
  url="https://go.dev/dl/go${GO_VERSION}.${CLOUDE_ROUTINES_GO_OS}-${CLOUDE_ROUTINES_GO_ARCH}.tar.gz"

  rm -rf "$CLOUDE_ROUTINES_GO_ROOT"
  download "$url" "$archive"
  tar -xzf "$archive" -C "$tmp_dir"
  mv "$tmp_dir/go" "$CLOUDE_ROUTINES_GO_ROOT"
  rm -rf "$tmp_dir"

  echo "Installed Go ${GO_VERSION} at $CLOUDE_ROUTINES_GO_ROOT"
}

install_node() {
  if [ -x "$CLOUDE_ROUTINES_NODE_ROOT/bin/node" ] && [ "$("$CLOUDE_ROUTINES_NODE_ROOT/bin/node" -p 'process.versions.node')" = "$NODE_VERSION" ]; then
    echo "Node ${NODE_VERSION} already installed at $CLOUDE_ROUTINES_NODE_ROOT"
    return
  fi

  local archive
  local tmp_dir
  local package_name
  local url

  package_name="node-v${NODE_VERSION}-${CLOUDE_ROUTINES_NODE_OS}-${CLOUDE_ROUTINES_NODE_ARCH}"
  archive="$CLOUDE_ROUTINES_TOOLCHAIN_DIR/${package_name}.tar.gz"
  tmp_dir="$(mktemp -d "$CLOUDE_ROUTINES_TOOLCHAIN_DIR/.node.XXXXXX")"
  url="https://nodejs.org/dist/v${NODE_VERSION}/${package_name}.tar.gz"

  rm -rf "$CLOUDE_ROUTINES_NODE_ROOT"
  download "$url" "$archive"
  tar -xzf "$archive" -C "$tmp_dir"
  mv "$tmp_dir/$package_name" "$CLOUDE_ROUTINES_NODE_ROOT"
  rm -rf "$tmp_dir"

  echo "Installed Node ${NODE_VERSION} at $CLOUDE_ROUTINES_NODE_ROOT"
}

install_go
install_node

# Refresh PATH after first-time installs. project-env only prepends toolchain
# directories that already exist.
source "$ROOT/scripts/project-env.sh"

echo ""
echo "Toolchain versions:"
go version
node -v
npm -v
echo ""
echo "Use the environment with:"
echo "  source scripts/project-env.sh"
