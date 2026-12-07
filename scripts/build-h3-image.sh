#!/usr/bin/env bash
# Build the backend image from this repository checkout.
# Usage: sudo ./scripts/build-h3-image.sh <tag> [source-dir] [version]
#   tag        image tag, e.g. 1.9.2-h3.1
#   source-dir repo checkout root (default: repo root)
#   version    value injected into buildinfo (default: v<tag prefix>)
set -euo pipefail

TAG="${1:?tag required, e.g. 1.9.2-h3.1}"
DEFAULT_SRC="$(cd "$(dirname "$0")/.." && pwd)"
SRC="${2:-$DEFAULT_SRC}"
VERSION="${3:-v${TAG%%-*}}"
LOG="/home/ubuntu/build-image-${TAG}.log"

echo "tag=$TAG version=$VERSION src=$SRC log=$LOG"

sudo docker buildx build --load \
  -f "$SRC/backend/Dockerfile" \
  --build-arg GOPROXY=https://goproxy.cn,direct \
  --build-arg BUILD_VERSION="$VERSION" \
  --build-arg BUILD_COMMIT=h3-merge \
  --build-arg BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t "bibiju/open-ai-canvas-backend:$TAG" \
  "$SRC" 2>&1 | tee "$LOG"

sudo docker images --format '{{.Repository}}:{{.Tag}} {{.Size}} {{.CreatedSince}}' | grep "open-ai-canvas-backend:$TAG"
echo "BUILD_DONE=$TAG"
