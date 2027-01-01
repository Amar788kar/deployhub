#!/usr/bin/env bash
# Creates .env from .env.example with random secrets.
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ -f .env ]]; then
  echo ".env existe deja, rien n'est modifie." >&2
  exit 1
fi

admin_pass="$(openssl rand -base64 18)"
sed -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" \
    -e "s|^JWT_SECRET=.*|JWT_SECRET=$(openssl rand -hex 32)|" \
    -e "s|^ADMIN_PASSWORD=.*|ADMIN_PASSWORD=${admin_pass}|" \
    -e "s|^GITHUB_WEBHOOK_SECRET=.*|GITHUB_WEBHOOK_SECRET=$(openssl rand -hex 32)|" \
    .env.example > .env
gid="$(stat -c %g /var/run/docker.sock 2>/dev/null || echo 0)"
sed -i "s|^DOCKER_GID=.*|DOCKER_GID=${gid}|" .env
chmod 600 .env
echo ".env cree. Admin : $(grep '^ADMIN_EMAIL=' .env | cut -d= -f2-) / ${admin_pass}"
