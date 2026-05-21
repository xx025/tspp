#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_DIR="$ROOT_DIR/dist"
TEMPLATE="$ROOT_DIR/packaging/nfpm.yaml.tmpl"
RENDERED_CONFIG="$DIST_DIR/nfpm.yaml"

VERSION="${1:-$(go run ./cmd/tspp --version)}"

detect_arch() {
  if command -v dpkg >/dev/null 2>&1; then
    dpkg --print-architecture
    return
  fi

  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    armv7l) echo "armhf" ;;
    *)
      echo "unsupported architecture: $(uname -m)" >&2
      exit 1
      ;;
  esac
}

if ! command -v nfpm >/dev/null 2>&1; then
  echo "nfpm is required to build the .deb package." >&2
  echo "Install it with:" >&2
  echo "  go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest" >&2
  exit 1
fi

ARCH="$(detect_arch)"

mkdir -p "$DIST_DIR"

(
  cd "$ROOT_DIR"
  go build -trimpath -ldflags "-s -w -X github.com/xx025/tspp/internal/tspp.Version=$VERSION" -o "$DIST_DIR/tspp" ./cmd/tspp
)

sed \
  -e "s/@ARCH@/$ARCH/g" \
  -e "s/@VERSION@/$VERSION/g" \
  "$TEMPLATE" > "$RENDERED_CONFIG"

TARGET="$DIST_DIR/tspp_${VERSION}_linux_${ARCH}.deb"
nfpm package --config "$RENDERED_CONFIG" --target "$TARGET"

echo "Built package: $TARGET"
