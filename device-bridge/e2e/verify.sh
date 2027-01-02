#!/bin/sh
# Standalone end-to-end acceptance. Existing services and databases are not used.
set -eu
impl=${1:-${KIKO_TEST_DEVICE_IMPL:-ts}}
if [ "$#" -gt 1 ] || { [ "$impl" != ts ] && [ "$impl" != swift ]; }; then
    echo "Usage: sh device-bridge/e2e/verify.sh [ts|swift]" >&2
    exit 2
fi
export KIKO_TEST_DEVICE_IMPL="$impl"
case ${KIKO_TEST_DEVICE_BINARY:-} in
    ''|/*) ;;
    *) export KIKO_TEST_DEVICE_BINARY="$PWD/$KIKO_TEST_DEVICE_BINARY" ;;
esac
cd "$(dirname "$0")/../.."
if [ "$impl" = ts ]; then
    set -- npm cc
else
    set -- swift
fi
for tool in go node initdb pg_ctl "$@"; do
    if ! command -v "$tool" >/dev/null; then
        echo "缺少依赖 / Missing dependency: $tool" >&2
        exit 1
    fi
done
if [ ! -x agent-engine/node_modules/.bin/pi ] || [ ! -x sandbox-runner/bin/sandbox-runner ] ||
   [ ! -f sandbox-runner/builtin-mcp/dist/http.js ]; then
    echo "请先构建 Engine 和 Runner 依赖，见设备共享说明 / Build Engine and Runner dependencies first. See device-bridge/README.md." >&2
    exit 1
fi
work=$(mktemp -d /tmp/kiko-device-test.XXXXXXXX)
cleanup_device_test() {
    if [ -f "$work/pg/postmaster.pid" ]; then
        pg_ctl -D "$work/pg" -m fast -w stop || return 1
    fi
    rm -r "$work"
}
trap cleanup_device_test EXIT
trap 'exit 1' INT TERM HUP
if [ "$impl" = ts ]; then
    if [ ! -d device-bridge/ts/node_modules ]; then
        npm --prefix device-bridge/ts ci
    fi
    npm --prefix device-bridge/ts test
else
    swift build --package-path device-bridge/swift
    sh device-bridge/swift/Scripts/test.sh
fi
go -C backend test -race -tags device_demo -count=5 -run '^TestDevice' ./internal/manager/device ./internal/manager/controller
# Each run has a private socket directory, no TCP listener and no shared schema.
initdb -D "$work/pg" -U kiko_device_test --locale=C --encoding=UTF8 --auth-local=trust --auth-host=reject > "$work/init.log"
pg_ctl -D "$work/pg" -l "$work/server.log" -o "-k $work -p 55821 -h ''" -w start
export BACKEND_TEST_DATABASE_URL="postgresql://kiko_device_test@/postgres?host=$work&port=55821&sslmode=disable"
export KIKO_RUNTIME_E2E=1 KIKO_TEST_DEVICE_EMBEDDED=1
go -C backend test -tags device_demo -race -count=1 -timeout 5m -v \
    -run '^(TestDeviceScopeRequiresRunningDirectWebInputAndCurrentAccess|TestDeviceBridgeEndToEnd)$' \
    ./internal/platform/repository
