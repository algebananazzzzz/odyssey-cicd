#!/usr/bin/env bash
set -euo pipefail

: "${ENV:?ENV is required}"
: "${PROJECT:?PROJECT is required}"
TAG="${TAG:-$(git describe --tags --always)}"

region="${AWS_REGION:-$(aws configure get region)}"
account="$(aws sts get-caller-identity --query Account --output text)"
registry="${account}.dkr.ecr.${region}.amazonaws.com"
image="${registry}/${ENV}-app-ecr-${PROJECT}:${TAG}"
function="${ENV}-app-func-${PROJECT}"

aws ecr get-login-password --region "$region" |
  docker login --username AWS --password-stdin "$registry" >&2

# Lambda runs x86_64 by default; build for it even on an arm64 machine.
docker build --platform linux/amd64 -t "$image" . >&2
docker push "$image" >&2

aws lambda update-function-code --function-name "$function" --image-uri "$image" >/dev/null
aws lambda wait function-updated --function-name "$function"

echo "$image"
