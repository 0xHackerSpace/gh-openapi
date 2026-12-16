# Política de segurança

## Como reportar

Não abra issue pública para vulnerabilidade. Use o relato privado do GitHub:
aba **Security** do repositório, **Report a vulnerability**
(Security Advisories). Descreva a versão, o passo a passo para reproduzir e o
impacto. Nunca cole token, `client_id` de tenant real nem conteúdo do
chaveiro no relato.

## O que conta como falha de segurança

- Vazamento de credencial: token do login, token do `gh`, token de renovação
  OAuth ou valor da variável `GH_OPENAPI_TOKEN_<NOME>` em saída, log, erro,
  `--dry-run` ou arquivo.
- Envio de credencial a uma origem errada (outro host, porta ou esquema, ou
  `http` fora de loopback), inclusive por redirect.
- Leitura de arquivo fora das pastas autorizadas por `--upload-dir` no
  servidor MCP.
- Contornar a validação, a confirmação de DELETE ou a confirmação das origens
  do login pelo navegador.

Comportamento já documentado como limitação (veja o
[README](README.md) e as [especificações](docs/specs/README.md)) não é
falha de segurança; abra uma issue comum.

## Versões com suporte

Só a última versão publicada recebe correção.
