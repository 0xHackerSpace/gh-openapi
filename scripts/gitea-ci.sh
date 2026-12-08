#!/usr/bin/env bash
# Espera o Gitea descartável do CI (serviço gitea do job e2e, imagem
# gitea/gitea:28.4.0, tag exata), cria o admin e um token de API. Exporta
# GITEA_URL e GITEA_TOKEN pelo GITHUB_ENV. Senha e token nunca vão para o
# log: são mascarados antes de qualquer uso e nunca impressos.
# Não use contra um Gitea de verdade.
set -euo pipefail
url=${GITEA_URL:-http://localhost:3000}
: "${GITEA_CONTAINER:?defina GITEA_CONTAINER com o id do serviço gitea}"
user=gh-openapi-ci

curl -fsS --retry 60 --retry-delay 3 --retry-all-errors -o /dev/null "$url/api/v1/version"

pass=$(head -c 24 /dev/urandom | base64 | tr -d '/+=')
echo "::add-mask::$pass"
docker exec -u git "$GITEA_CONTAINER" gitea admin user create --admin \
  --username "$user" --password "$pass" --email "$user@example.com" \
  --must-change-password=false >/dev/null

# Autenticação básica por arquivo de configuração na entrada padrão: a senha
# não aparece nos argumentos do curl.
resp=$(printf 'user = "%s:%s"\n' "$user" "$pass" | curl -fsS -K - \
  -H 'Content-Type: application/json' \
  -d '{"name":"gh-openapi-ci","scopes":["write:repository","write:user"]}' \
  "$url/api/v1/users/$user/tokens")
token=$(jq -er .sha1 <<<"$resp")
echo "::add-mask::$token"
# Para a sonda (T01 da SPEC-007): só as chaves da resposta, nunca os valores.
echo "sonda: resposta da criação de token tem as chaves: $(jq -r 'keys | join(",")' <<<"$resp")"

{
  echo "GITEA_URL=$url"
  echo "GITEA_TOKEN=$token"
} >>"$GITHUB_ENV"
