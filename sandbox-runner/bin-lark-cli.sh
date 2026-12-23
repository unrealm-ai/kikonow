#!/bin/sh
set -eu
if [ -n "${LARKSUITE_CLI_TENANT_ACCESS_TOKEN:-}" ] && [ -n "${LARKSUITE_CLI_APP_ID:-}" ]; then
  test -z "${LARKSUITE_CLI_AUTH_PROXY:-}${LARKSUITE_CLI_PROXY_KEY:-}" || exit 2
  unset LARKSUITE_CLI_APP_SECRET LARKSUITE_CLI_USER_ACCESS_TOKEN
  exec /opt/kikoteam/lark-cli-direct "$@"
fi
if [ -z "${LARKSUITE_CLI_AUTH_PROXY:-}" ] || [ -z "${LARKSUITE_CLI_PROXY_KEY:-}" ] || [ -z "${LARKSUITE_CLI_APP_ID:-}" ]; then
  printf '%s\n' 'Feishu CLI is not authorized for the current employee and turn.' >&2
  exit 2
fi
unset LARKSUITE_CLI_APP_SECRET LARKSUITE_CLI_TENANT_ACCESS_TOKEN LARKSUITE_CLI_USER_ACCESS_TOKEN
export LARKSUITE_CLI_STRICT_MODE=bot LARKSUITE_CLI_DEFAULT_AS=bot LARKSUITE_CLI_BRAND=feishu
exec /opt/kikoteam/bin/lark-cli-authsidecar "$@"
