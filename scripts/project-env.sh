#!/usr/bin/env bash

_cr_env_fail() {
  echo "project-env: $*" >&2
  return 1 2>/dev/null || exit 1
}

if [ -n "${BASH_SOURCE[0]-}" ]; then
  _cr_env_script="${BASH_SOURCE[0]}"
elif [ -n "${ZSH_VERSION:-}" ]; then
  eval '_cr_env_script="${(%):-%x}"'
else
  _cr_env_script="$0"
fi

_cr_env_dir="$(CDPATH= cd "$(dirname "$_cr_env_script")" && pwd)" || _cr_env_fail "cannot resolve script directory"
_cr_env_root="$(CDPATH= cd "$_cr_env_dir/.." && pwd)" || _cr_env_fail "cannot resolve project root"

export CLOUDE_ROUTINES_ROOT="$_cr_env_root"
export GO_VERSION="${GO_VERSION:-1.26.4}"
export NODE_VERSION="${NODE_VERSION:-24.14.0}"

_cr_env_uname_s="$(uname -s)"
_cr_env_uname_m="$(uname -m)"

case "$_cr_env_uname_s" in
  Darwin)
    _cr_env_go_os="darwin"
    _cr_env_node_os="darwin"
    ;;
  Linux)
    _cr_env_go_os="linux"
    _cr_env_node_os="linux"
    ;;
  *)
    _cr_env_fail "unsupported OS: $_cr_env_uname_s"
    ;;
esac

case "$_cr_env_uname_m" in
  arm64|aarch64)
    _cr_env_go_arch="arm64"
    _cr_env_node_arch="arm64"
    ;;
  x86_64|amd64)
    _cr_env_go_arch="amd64"
    _cr_env_node_arch="x64"
    ;;
  *)
    _cr_env_fail "unsupported architecture: $_cr_env_uname_m"
    ;;
esac

export CLOUDE_ROUTINES_GO_OS="$_cr_env_go_os"
export CLOUDE_ROUTINES_GO_ARCH="$_cr_env_go_arch"
export CLOUDE_ROUTINES_NODE_OS="$_cr_env_node_os"
export CLOUDE_ROUTINES_NODE_ARCH="$_cr_env_node_arch"
export CLOUDE_ROUTINES_TOOLCHAIN_DIR="$_cr_env_root/.local/toolchains"
export CLOUDE_ROUTINES_GO_ROOT="$CLOUDE_ROUTINES_TOOLCHAIN_DIR/go${GO_VERSION}"
export CLOUDE_ROUTINES_NODE_ROOT="$CLOUDE_ROUTINES_TOOLCHAIN_DIR/node-v${NODE_VERSION}-${_cr_env_node_os}-${_cr_env_node_arch}"

export GOROOT="$CLOUDE_ROUTINES_GO_ROOT"
export GOTOOLCHAIN=local
export GOMODCACHE="$_cr_env_root/.local/go/pkg/mod"
export GOCACHE="$_cr_env_root/.local/go/build-cache"
export NPM_CONFIG_CACHE="$_cr_env_root/.local/npm-cache"

if [ "${TMPDIR:-}" = "$_cr_env_root/.local/tmp" ]; then
  unset TMPDIR
fi
if [ "${GOTMPDIR:-}" = "$_cr_env_root/.local/tmp" ]; then
  unset GOTMPDIR
fi

mkdir -p "$GOMODCACHE" "$GOCACHE" "$NPM_CONFIG_CACHE"

_cr_env_path_prepend() {
  if [ -d "$1" ]; then
    case ":$PATH:" in
      *":$1:"*) ;;
      *) PATH="$1${PATH:+:$PATH}" ;;
    esac
  fi
}

_cr_env_path_prepend "$CLOUDE_ROUTINES_NODE_ROOT/bin"
_cr_env_path_prepend "$CLOUDE_ROUTINES_GO_ROOT/bin"
export PATH

unset -f _cr_env_path_prepend 2>/dev/null || true
unset _cr_env_script _cr_env_dir _cr_env_root _cr_env_uname_s _cr_env_uname_m
unset _cr_env_go_os _cr_env_go_arch _cr_env_node_os _cr_env_node_arch

if [ "${BASH_SOURCE[0]-$0}" = "$0" ] && [ -z "${ZSH_EVAL_CONTEXT:-}" ]; then
  echo "Project environment prepared for this process."
  echo "To use it in your shell, run:"
  echo "  source scripts/project-env.sh"
fi
