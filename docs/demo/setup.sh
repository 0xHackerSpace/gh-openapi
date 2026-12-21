# Hidden setup shared by the demo tapes: neutral prompt, throwaway gh config
# and working directory. Regenerate the GIFs from the repository root with:
#   make build && for t in commands init schemas validation; do GH_OPENAPI_BIN=$PWD/gh-openapi vhs "docs/demo/$t.tape"; done
# mcp.tape has its own steps, in setup-mcp.sh.
# Without GH_OPENAPI_BIN, the installed extension (gh openapi) is used.
export PS1='$ '
export GH_CONFIG_DIR=/tmp/gh-openapi-demo/.gh
if [ -n "$GH_OPENAPI_BIN" ]; then
  gh() { if [ "$1" = openapi ]; then shift; "$GH_OPENAPI_BIN" "$@"; else command gh "$@"; fi; }
fi
rm -rf /tmp/gh-openapi-demo && mkdir -p /tmp/gh-openapi-demo && cd /tmp/gh-openapi-demo || return
