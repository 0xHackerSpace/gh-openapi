# Hidden setup for mcp.tape: a real Claude Code session against a local mock.
# Uses your Claude account, so it is recorded by hand and the answer varies.
# DEMO_DIR must be inside a folder Claude Code already trusts. From the root:
#   make build && DEMO_DIR=<folder> GH_OPENAPI_BIN=$PWD/gh-openapi vhs docs/demo/mcp.tape
# Then crop the Claude Code header (it shows the account plan) and the footer:
#   ffmpeg -y -i /tmp/gh-openapi-mcp-raw.gif -filter_complex \
#     "crop=iw:ih-160:0:110,split[a][b];[a]palettegen[p];[b][p]paletteuse" docs/demo/mcp.gif
# Check every frame for account data before committing the GIF.
export PS1='$ '
: "${DEMO_DIR:?set DEMO_DIR}" "${GH_OPENAPI_BIN:?set GH_OPENAPI_BIN}"
mkdir -p "$DEMO_DIR/pet-store"
python3 docs/demo/petstore_mock.py &
mock_pid=$!
trap 'kill $mock_pid 2>/dev/null' EXIT HUP TERM
sleep 1
cd "$DEMO_DIR/pet-store" || return
export GH_CONFIG_DIR=$PWD/.gh IS_DEMO=1 CLAUDE_CODE_HIDE_CWD=1 CLAUDE_CODE_DISABLE_CLAUDE_MDS=1
"$GH_OPENAPI_BIN" init --title 'Pet Store' --component Pet --server http://localhost:18080 --force
"$GH_OPENAPI_BIN" api add petstore ./openapi.yaml --force --yes
printf '{"mcpServers":{"petstore":{"command":"%s","args":["mcp","petstore"]}}}' "$GH_OPENAPI_BIN" > mcp.json
# Leaves out personal settings, CLAUDE.md files and other MCP servers.
claude() {
  command claude --model sonnet --setting-sources project --strict-mcp-config \
    --mcp-config mcp.json --tools Read --allowedTools mcp__petstore \
    --permission-mode default --verbose
}
