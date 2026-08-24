#!/usr/bin/env bash
# build_benzhi_docker.sh <镜像名> <平台>
# 用于评测构建：基于 benzhi.Dockerfile 构建指定平台的本地镜像。
set -euo pipefail

IMAGE_NAME="${1:-my-project}"
PLATFORM="${2:-linux/amd64}"

if [ -z "${IMAGE_NAME}" ]; then
  echo "usage: bash build_benzhi_docker.sh <镜像名> <平台>" >&2
  exit 1
fi

echo "building ${IMAGE_NAME} for ${PLATFORM} (benzhi)"
docker buildx build --platform "${PLATFORM}" -f benzhi.Dockerfile -t "${IMAGE_NAME}:${PLATFORM##*/}" .

echo "built ${IMAGE_NAME}:${PLATFORM##*/}"
