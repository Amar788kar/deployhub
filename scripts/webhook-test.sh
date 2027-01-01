#!/usr/bin/env bash
# Sends a signed GitHub "push" webhook to a local DeployHub, as GitHub would.
#
#   scripts/webhook-test.sh [-u URL] [-r owner/repo] [-b branch] [-d delivery-id] [-e event]
#
# The secret comes from GITHUB_WEBHOOK_SECRET, or from .env. It is never printed.
# Send the same -d twice to check that redeliveries are ignored.
set -euo pipefail
cd "$(dirname "$0")/.."

url="http://127.0.0.1:8080/webhooks/github"
repo="Amar788kar/node-render-demo-"
branch="deployhub"
event="push"
delivery="$(cat /proc/sys/kernel/random/uuid 2>/dev/null || uuidgen)"

while getopts "u:r:b:d:e:h" opt; do
  case "$opt" in
    u) url="$OPTARG" ;;
    r) repo="$OPTARG" ;;
    b) branch="$OPTARG" ;;
    d) delivery="$OPTARG" ;;
    e) event="$OPTARG" ;;
    *) sed -n '2,8p' "$0"; exit 2 ;;
  esac
done

secret="${GITHUB_WEBHOOK_SECRET:-}"
if [[ -z "$secret" && -f .env ]]; then
  secret="$(grep -E '^GITHUB_WEBHOOK_SECRET=' .env | tail -n1 | cut -d= -f2-)"
fi
if [[ -z "$secret" ]]; then
  echo "GITHUB_WEBHOOK_SECRET est vide (ni dans l'environnement ni dans .env)." >&2
  exit 1
fi

# Minimal push payload with the fields DeployHub reads. jq builds the JSON,
# so the repository and branch are never spliced into it as raw text.
payload="$(jq -cn --arg repo "$repo" --arg ref "refs/heads/$branch" '{
  ref: $ref,
  before: "0000000000000000000000000000000000000000",
  after: "1111111111111111111111111111111111111111",
  deleted: false,
  repository: {
    full_name: $repo,
    html_url: ("https://github.com/" + $repo),
    clone_url: ("https://github.com/" + $repo + ".git")
  }
}')"

# HMAC-SHA256 of the exact bytes sent. The secret goes through the
# environment, not the command line (which any local user can read in /proc).
signature="sha256=$(printf '%s' "$payload" | DH_SECRET="$secret" python3 -c '
import hashlib, hmac, os, sys
print(hmac.new(os.environ["DH_SECRET"].encode(), sys.stdin.buffer.read(), hashlib.sha256).hexdigest())')"

echo "POST $url  event=$event  delivery=$delivery  ref=refs/heads/$branch" >&2
printf '%s' "$payload" | curl -sS -X POST "$url" \
  -H "Content-Type: application/json" \
  -H "User-Agent: GitHub-Hookshot/deployhub-test" \
  -H "X-GitHub-Event: $event" \
  -H "X-GitHub-Delivery: $delivery" \
  -H "X-Hub-Signature-256: $signature" \
  --data-binary @- -w '\nHTTP %{http_code}\n'
