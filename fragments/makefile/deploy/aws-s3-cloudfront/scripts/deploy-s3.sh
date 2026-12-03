#!/usr/bin/env bash
set -euo pipefail

: "${ENV:?ENV is required}"
: "${PROJECT:?PROJECT is required}"
: "${DIST:?DIST is required}"
[ -d "$DIST" ] || { echo "$DIST does not exist; run make build first" >&2; exit 1; }

bucket="${ENV}-web-bucket-${PROJECT}"
comment="${ENV}-web-cdn-${PROJECT}"

aws s3 sync "$DIST/" "s3://$bucket" --delete >&2

id="$(aws cloudfront list-distributions \
  --query "DistributionList.Items[?Comment=='$comment'].Id | [0]" --output text)"
if [ -z "$id" ] || [ "$id" = None ]; then
  echo "no CloudFront distribution with comment $comment; run make infra ENV=$ENV first" >&2
  exit 1
fi
aws cloudfront create-invalidation --distribution-id "$id" --paths '/*' \
  --query Invalidation.Id --output text
