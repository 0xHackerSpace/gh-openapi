#!/usr/bin/env bash
# Espera o Mealie descartável do CI, entra com o usuário inicial e cria um
# token de API. Exporta MEALIE_URL e MEALIE_TOKEN pelo GITHUB_ENV.
# Não use contra um Mealie de verdade.
set -euo pipefail
url=${MEALIE_URL:-http://localhost:9000}

curl -fsS --retry 60 --retry-delay 3 --retry-all-errors -o /dev/null "$url/api/app/about"

# credenciais padrão e públicas de uma instalação nova do Mealie
session=$(curl -fsS "$url/api/auth/token" \
  --data-urlencode username=changeme@example.com \
  --data-urlencode password=MyPassword | jq -er .access_token)
echo "::add-mask::$session"

token=$(curl -fsS "$url/api/users/api-tokens" \
  -H "Authorization: Bearer $session" -H 'Content-Type: application/json' \
  -d '{"name":"ci"}' | jq -er .token)
echo "::add-mask::$token"

{
  echo "MEALIE_URL=$url"
  echo "MEALIE_TOKEN=$token"
} >>"$GITHUB_ENV"
