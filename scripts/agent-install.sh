#!/bin/sh
set -eu

MODE="install"
VERSION="latest"
GITHUB_PROXY=""
DOWNLOAD_URL=""
REPO="moyefu/frp-panel"
BINARY_TYPE="agent"
BINARY_TYPE_EXPLICIT="0"
INSTALL_DIR=""
INSECURE="0"

usage() {
  cat <<'EOF'
Usage:
  agent-install.sh [options] -- <frp-panel args...>

Options:
  --mode <run|install|join-install>     Run directly, install service, or join + install service (default: install)
  --version <tag>                       Release version tag or latest (default: latest)
  --github-proxy <prefix>               GitHub download mirror prefix, e.g. https://githubdown.moyefu.cn/
  --download-url <url>                  Custom direct binary download URL (overrides --github-proxy and --version)
  --repo <owner/repo>                   GitHub repository (default: moyefu/frp-panel)
  --binary-type <agent|agent-lite|full> Release binary flavor (default: agent; auto agent-lite on MIPS)
  --install-dir <dir>                   Installation directory override
  --insecure                            Allow insecure TLS when downloading
  -h, --help                            Show this help
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --mode)
      MODE="${2:-}"
      shift 2
      ;;
    --version)
      VERSION="${2:-}"
      shift 2
      ;;
    --github-proxy)
      GITHUB_PROXY="${2:-}"
      shift 2
      ;;
    --download-url)
      DOWNLOAD_URL="${2:-}"
      shift 2
      ;;
    --repo)
      REPO="${2:-}"
      shift 2
      ;;
    --binary-type)
      BINARY_TYPE="${2:-}"
      BINARY_TYPE_EXPLICIT="1"
      shift 2
      ;;
    --install-dir)
      INSTALL_DIR="${2:-}"
      shift 2
      ;;
    --insecure)
      INSECURE="1"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    --)
      shift
      break
      ;;
    *)
      echo "Unknown option: $1 (use -- before frp-panel arguments)" >&2
      usage >&2
      exit 1
      ;;
  esac
done

case "$MODE" in
  run|install|join-install) ;;
  *)
    echo "Unsupported --mode: $MODE (expected run, install, or join-install)" >&2
    exit 1
    ;;
esac

case "$BINARY_TYPE" in
  agent) PREFIX="frp-panel-agent" ;;
  agent-lite) PREFIX="frp-panel-agent-lite" ;;
  full) PREFIX="frp-panel" ;;
  *)
    echo "Unsupported --binary-type: $BINARY_TYPE (expected agent, agent-lite, or full)" >&2
    exit 1
    ;;
esac

detect_os() {
  raw_os="$(uname -s | tr 'A-Z' 'a-z')"
  case "$raw_os" in
    linux) echo "linux" ;;
    darwin) echo "darwin" ;;
    *)
      echo "Unsupported operating system: $raw_os" >&2
      exit 1
      ;;
  esac
}

detect_mips_endian() {
  for probe in /bin/sh /bin/busybox; do
    [ -r "$probe" ] || continue
    data=""
    if command -v od >/dev/null 2>&1; then
      data="$(od -An -tx1 -j5 -N1 "$probe" 2>/dev/null | tr -d ' \t\r\n' || true)"
    elif command -v hexdump >/dev/null 2>&1; then
      data="$(hexdump -s 5 -n 1 -e '1/1 "%02x"' "$probe" 2>/dev/null || true)"
    fi
    case "$data" in
      01) echo "le"; return 0 ;;
      02) echo "be"; return 0 ;;
    esac
  done
  if [ -r /etc/openwrt_release ]; then
    case "$(grep -E 'OPENWRT_ARCH|DISTRIB_ARCH' /etc/openwrt_release 2>/dev/null || true)" in
      *mipsel*|*mips64el*) echo "le"; return 0 ;;
    esac
  fi
  echo "be"
}

detect_arch() {
  raw_arch="$(uname -m)"
  case "$raw_arch" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    armv7l|armv7) echo "armv7l" ;;
    armv6l|armv6) echo "armv6l" ;;
    riscv64) echo "riscv64" ;;
    mipsel|mipsle) echo "mipsle" ;;
    mips)
      if [ "$(detect_mips_endian)" = "le" ]; then
        echo "mipsle"
      else
        echo "mips"
      fi
      ;;
    mips64el|mips64le) echo "mips64le" ;;
    mips64)
      if [ "$(detect_mips_endian)" = "le" ]; then
        echo "mips64le"
      else
        echo "mips64"
      fi
      ;;
    *)
      echo "Unsupported CPU architecture: $raw_arch" >&2
      exit 1
      ;;
  esac
}

normalize_proxy() {
  p="$1"
  if [ -z "$p" ]; then
    echo ""
    return
  fi
  while :; do
    case "$p" in
      */) p="${p%/}" ;;
      *) break ;;
    esac
  done
  echo "${p}/"
}

download_file() {
  url="$1"
  dest="$2"
  if command -v curl >/dev/null 2>&1; then
    if [ "$INSECURE" = "1" ]; then
      curl -fSLk "$url" -o "$dest"
    else
      curl -fSL "$url" -o "$dest"
    fi
  elif command -v wget >/dev/null 2>&1; then
    if [ "$INSECURE" = "1" ] && wget --help 2>&1 | grep -q -- --no-check-certificate; then
      wget --no-check-certificate -O "$dest" "$url"
    else
      wget -O "$dest" "$url"
    fi
  elif command -v uclient-fetch >/dev/null 2>&1; then
    if [ "$INSECURE" = "1" ]; then
      uclient-fetch --no-check-certificate -O "$dest" "$url"
    else
      uclient-fetch -O "$dest" "$url"
    fi
  else
    echo "Error: neither curl, wget, nor uclient-fetch is installed." >&2
    exit 1
  fi
}

setup_sudo() {
  if [ "$(id -u)" -eq 0 ]; then
    SUDO=""
  elif command -v sudo >/dev/null 2>&1; then
    SUDO="sudo"
  else
    echo "Error: root privileges or sudo are required for mode '$MODE'." >&2
    exit 1
  fi
}

OS="$(detect_os)"
ARCH="$(detect_arch)"
if [ "$BINARY_TYPE" = "agent-lite" ] && [ "$OS" != "linux" ] && [ -z "$DOWNLOAD_URL" ]; then
  echo "Error: --binary-type agent-lite is only supported on Linux (detected: ${OS}/${ARCH})." >&2
  exit 1
fi
case "$ARCH" in
  mips|mipsle|mips64|mips64le)
    if [ -z "$DOWNLOAD_URL" ]; then
      if [ "$BINARY_TYPE_EXPLICIT" = "0" ]; then
        echo "Info: defaulting to router agent-lite binary for linux/${ARCH}." >&2
        BINARY_TYPE="agent-lite"
        PREFIX="frp-panel-agent-lite"
      elif [ "$BINARY_TYPE" = "full" ]; then
        echo "Warning: full binary is not published for linux/${ARCH}; falling back to router frp-panel-agent-lite binary." >&2
        BINARY_TYPE="agent-lite"
        PREFIX="frp-panel-agent-lite"
      fi
    fi
    ;;
esac
if [ -n "$DOWNLOAD_URL" ]; then
  URL="$DOWNLOAD_URL"
else
  PROXY_PREFIX="$(normalize_proxy "$GITHUB_PROXY")"
  if [ -z "$VERSION" ] || [ "$VERSION" = "latest" ]; then
    RELEASE_PATH="latest/download"
  else
    RELEASE_PATH="download/${VERSION}"
  fi
  URL="${PROXY_PREFIX}https://github.com/${REPO}/releases/${RELEASE_PATH}/${PREFIX}-${OS}-${ARCH}"
fi

echo "Detected platform: ${OS}/${ARCH}"
echo "Downloading binary from: ${URL}"

if [ "$MODE" = "run" ]; then
  TARGET_DIR="${INSTALL_DIR:-.}"
  mkdir -p "$TARGET_DIR"
  BIN="${TARGET_DIR%/}/frp-panel"
  TMP="${BIN}.new"
  download_file "$URL" "$TMP"
  chmod 755 "$TMP"
  mv -f "$TMP" "$BIN"
  echo "Starting ${BIN}..."
  exec "$BIN" "$@"
fi

setup_sudo
if [ -n "$INSTALL_DIR" ]; then
  TARGET_DIR="$INSTALL_DIR"
elif case ":${PATH:-}:" in *":/usr/local/bin:"*) false ;; *) [ -e /etc/openwrt_release ] || [ -x /sbin/procd ] ;; esac; then
  TARGET_DIR="/usr/bin"
else
  TARGET_DIR="/usr/local/bin"
fi
$SUDO mkdir -p "$TARGET_DIR"
BIN="${TARGET_DIR%/}/frp-panel"
TMP="${BIN}.new"
if [ -z "$SUDO" ]; then
  download_file "$URL" "$TMP"
  chmod 755 "$TMP"
  mv -f "$TMP" "$BIN"
else
  LOCAL_TMP="$(mktemp)"
  trap 'rm -f "$LOCAL_TMP"' EXIT
  download_file "$URL" "$LOCAL_TMP"
  chmod 755 "$LOCAL_TMP"
  $SUDO mv -f "$LOCAL_TMP" "$BIN"
  trap - EXIT
fi

if [ "$MODE" = "install" ]; then
  $SUDO "$BIN" install "$@"
  $SUDO "$BIN" start agent
  echo "frp-panel Agent service installed and started: ${BIN}"
  exit 0
fi

# join-install mode: join using --join-token and persist identity to /etc/frpp-v02/agent.json
if [ "${1:-}" = "agent" ]; then
  shift
fi
STATE_DIR="/etc/frpp-v02"
STATE_FILE="${STATE_DIR}/agent.json"
$SUDO mkdir -p "$STATE_DIR"
$SUDO chmod 700 "$STATE_DIR"
$SUDO "$BIN" join --state-file "$STATE_FILE" "$@"
$SUDO "$BIN" install agent --state-file "$STATE_FILE"
$SUDO "$BIN" start agent
echo "frp-panel Agent joined, installed as service, and started: ${BIN}"
