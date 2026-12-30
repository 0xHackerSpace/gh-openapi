#!/usr/bin/env bash
# Espera o Mealie descartável do CI, entra com o usuário inicial e cria um
# token de API. Exporta MEALIE_URL, MEALIE_TOKEN, MEALIE_USER e
# MEALIE_PASSWORD (para o e2e do corpo urlencoded, SPEC-017) pelo GITHUB_ENV.
# Não use contra um Mealie de verdade.
set -euo pipefail
url=${MEALIE_URL:-http://localhost:9000}

curl -fsS --retry 60 --retry-delay 3 --retry-all-errors -o /dev/null "$url/api/app/about"

# credenciais padrão e públicas de uma instalação nova do Mealie
user=changeme@example.com
password=MyPassword
echo "::add-mask::$password"
session=$(curl -fsS "$url/api/auth/token" \
  --data-urlencode "username=$user" \
  --data-urlencode "password=$password" | jq -er .access_token)
echo "::add-mask::$session"

token=$(curl -fsS "$url/api/users/api-tokens" \
  -H "Authorization: Bearer $session" -H 'Content-Type: application/json' \
  -d '{"name":"ci"}' | jq -er .token)
echo "::add-mask::$token"

{
  echo "MEALIE_URL=$url"
  echo "MEALIE_TOKEN=$token"
  echo "MEALIE_USER=$user"
  echo "MEALIE_PASSWORD=$password"
} >>"$GITHUB_ENV"
