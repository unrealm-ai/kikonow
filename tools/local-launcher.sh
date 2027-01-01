#!/bin/sh
# Local-only Compose launcher. Never replaces configuration or removes data.
set -eu
umask 077
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P)
cd "$root"
. "$root/tools/docker-support.sh"
. "$root/tools/local-release.sh"

state=$root/.kiko-local
lock=$state/start.lock.d
config=$root/.env
marker=$state/config.sha256
runtime=$state/runtime.env
volume=kikonow-local-postgres-data
pending=
scratch=
owns_lock=no
command=up
command_seen=no
update=no
source_build=no
host_mode=no
requested_origin=
requested_port=
release_version=
release_compose=
compose_include_xhs=no

usage() {
    printf '%s\n' '用法：./start.sh [init|up|restart|down|status|logs|xhs] [--host [--origin URL]] [--port PORT] [--version VERSION | --update | --build]' \
        '本地模式自动初始化账号；--host 不建账号，部署者自行注册。' \
        '小红书和本地 Codex 按需自动启动；xhs、codex start 仅用于排障。' \
        '宿主机 Codex 未登录或失效时，在终端运行 codex login。' \
        '默认拉取 GHCR 最新完整镜像批次。--version 指定正式标签或完整 SHA；--build 从当前源码构建。'
}

cleanup() {
    cleanup_docker_setup
    if [ -n "$pending" ]; then rm -f "$pending"; fi
    if [ -n "$scratch" ]; then rm -rf "$scratch"; fi
    if [ "$owns_lock" = yes ]; then
        rm -f "$lock/pid"
        rmdir "$lock" || :
    fi
}

interrupted() {
    trap '' HUP INT TERM
    cancel_running_step
    printf '%s\n' '已中止等待；已完成的安装步骤或容器可能保留，请检查后重试。' >&2
    exit "$1"
}

trap cleanup 0
trap 'interrupted 129' HUP
trap 'interrupted 130' INT
trap 'interrupted 143' TERM

exists() { [ -e "$1" ] || [ -L "$1" ]; }

# BSD (macOS) and GNU/BusyBox (Linux) stat have different option syntax.
owner_only() {
    metadata=$(stat -f '%Lp %u' "$1" 2>/dev/null) ||
        metadata=$(stat -c '%a %u' "$1" 2>/dev/null) || return 1
    mode=${metadata%% *}
    owner=${metadata#* }
    case $mode in 0|[0-7]00) ;; *) return 1 ;; esac
    [ "$owner" = "$(id -u)" ]
}

prepare_state() {
    if ! exists "$state"; then mkdir -m 700 "$state" 2>/dev/null || :; fi
    [ ! -L "$state" ] && [ -d "$state" ] && owner_only "$state" ||
        die '.kiko-local 必须是仅所有者可访问的真实目录（chmod 700 .kiko-local）。'
}

acquire_lock() {
    prepare_state
    if [ "${KIKO_LOCAL_UPDATE_LOCK_PID:-}" = "$$" ] && [ "$command" = up ] &&
        [ "$update" = no ] && [ ! -L "$lock" ] && [ -d "$lock" ] && owner_only "$lock" &&
        [ ! -L "$lock/pid" ] && [ -f "$lock/pid" ] && owner_only "$lock/pid" &&
        [ "$(cat "$lock/pid")" = "$$" ]; then
        owns_lock=yes
        unset KIKO_LOCAL_UPDATE_LOCK_PID
        return
    fi
    unset KIKO_LOCAL_UPDATE_LOCK_PID
    if ! mkdir -m 700 "$lock" 2>/dev/null; then
        die '本地启动器被锁定。请等待其他操作完成。如确认启动器及其子进程均已退出，再手动移除 .kiko-local/start.lock.d；不要删除数据库卷或配置。'
    fi
    owns_lock=yes
    printf '%s\n' "$$" > "$lock/pid"
}

# Parse only data. The intermediate file carries one literal KEY=value per line and
# remains owner-only. It is never sourced or expanded as shell code.
parse_env() {
    env_path=$1
    [ ! -L "$env_path" ] && [ -f "$env_path" ] && owner_only "$env_path" ||
        die "$2 must be a regular owner-only file (chmod 600)."
    LC_ALL=C tr -d '\000' < "$env_path" | cmp -s "$env_path" - ||
        die 'invalid byte in dotenv file'
    LC_ALL=C awk '
        BEGIN { sq=sprintf("%c",39); dq=sprintf("%c",34); bs=sprintf("%c",92) }
        function fail(msg) { print msg > "/dev/stderr"; exit 1 }
        { sub(/^[[:space:]]+/, ""); sub(/[[:space:]]+$/, "")
          if ($0 == "" || substr($0,1,1) == "#") next
          sep=index($0,"=")
          key=substr($0,1,sep-1)
          value=substr($0,sep+1)
          if (!sep || key !~ /^[A-Z][A-Z0-9_]*$/ || key in seen) fail("invalid or duplicate .env key")
          seen[key]=1
          if (length(value)>=2 && substr(value,1,1)==sq && substr(value,length(value),1)==sq) {
            value=substr(value,2,length(value)-2)
            if (index(value,sq) || index(value,bs)) fail("embedded quotes and escapes are unsupported in .env values")
          } else if (index(value,dq) || index(value,sq) || index(value,"$") || index(value,"#") ||
                     index(value,bs) || value ~ /[[:space:]]/) {
            fail("quote literal values with single quotes; interpolation is unsupported")
          }
          print key "=" value
        }' "$env_path"
}

valid_origin() {
    printf '%s\n' "$1" | LC_ALL=C grep -Eq '^https?://(\[[0-9a-fA-F:]+\]|[A-Za-z0-9][A-Za-z0-9.-]*)(:[0-9]{1,5})?$'
}

load_config() {
    parse_env "$config" '.env' > "$scratch/config" || exit 1
    db= db_user= db_password= auth= origin= storage= xhs_token=
    bind=${KIKO_LOCAL_BIND:-} bootstrap_password=${KIKO_BOOTSTRAP_PASSWORD:-}
    codex_ws_url=${KIKO_LOCAL_CODEX_WS_URL:-}
    codex_ws_token=${KIKO_LOCAL_CODEX_WS_TOKEN:-}
    codex_bridge_port=${KIKO_CODEX_MCP_HOST_PORT:-4188}
    port=18080 sandbox_mode=${KIKO_SANDBOX_MODE:-} sandbox_image=${KIKO_SANDBOX_IMAGE:-}
    while IFS= read -r item; do
        value=${item#*=}
        case ${item%%=*} in
            POSTGRES_DB) db=$value ;;
            POSTGRES_USER) db_user=$value ;;
            POSTGRES_PASSWORD) db_password=$value ;;
            KIKO_AUTH_SECRET) auth=$value ;;
            KIKO_LOCAL_PORT) port=$value ;;
            KIKO_PUBLIC_ORIGIN) origin=$value ;;
            KIKO_LOCAL_BIND) bind=$value ;;
            KIKO_BOOTSTRAP_PASSWORD) bootstrap_password=$value ;;
            KIKO_STORAGE_LOCAL_ROOT) storage=$value ;;
            KIKO_XHS_RUNTIME_TOKEN) xhs_token=$value ;;
            KIKO_LOCAL_CODEX_WS_URL) codex_ws_url=$value ;;
            KIKO_LOCAL_CODEX_WS_TOKEN) codex_ws_token=$value ;;
            KIKO_CODEX_MCP_HOST_PORT) codex_bridge_port=${value:-4188} ;;
            KIKO_SANDBOX_MODE) sandbox_mode=$value ;;
            KIKO_SANDBOX_IMAGE) sandbox_image=$value ;;
        esac
    done < "$scratch/config"
    if [ "$host_mode" = yes ]; then
        sandbox_mode=${sandbox_mode:-podman}
        bind=${bind:-0.0.0.0}
    else
        sandbox_mode=${sandbox_mode:-process}
        bind=${bind:-127.0.0.1}
    fi
    port=${requested_port:-$port}
    case $sandbox_mode in process|podman) ;; *) die 'KIKO_SANDBOX_MODE must be process or podman' ;; esac
    if [ -n "$xhs_token" ]; then
        case $xhs_token in *[!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-]*)
            die 'KIKO_XHS_RUNTIME_TOKEN must be 32+ URL-safe characters' ;;
        esac
        [ "${#xhs_token}" -ge 32 ] || die 'KIKO_XHS_RUNTIME_TOKEN must be 32+ URL-safe characters'
    fi
    for key in POSTGRES_DB POSTGRES_USER; do
        case $key in POSTGRES_DB) value=$db ;; *) value=$db_user ;; esac
        case $value in
            ''|[!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_]*|*[!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_]*)
                die "$key must be a simple SQL identifier" ;;
        esac
    done
    case $db_password in
        *[!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-]*)
            die 'POSTGRES_PASSWORD must contain 24+ URL-safe letters/digits/_/-' ;;
    esac
    [ "${#db_password}" -ge 24 ] || die 'POSTGRES_PASSWORD must contain 24+ URL-safe letters/digits/_/-'
    [ "$(printf '%s' "$auth" | LC_ALL=C wc -c)" -ge 32 ] || die 'KIKO_AUTH_SECRET must be 32+ bytes'
    case $port in ''|*[!0123456789]*) die 'KIKO_LOCAL_PORT must be 1024..65535' ;; esac
    # Strip leading zeroes only for the numeric bound, not the literal origin comparison.
    numeric_port=$port
    while [ "${numeric_port#0}" != "$numeric_port" ]; do numeric_port=${numeric_port#0}; done
    [ -n "$numeric_port" ] && [ "${#numeric_port}" -le 5 ] &&
        [ "$numeric_port" -ge 1024 ] && [ "$numeric_port" -le 65535 ] ||
        die 'KIKO_LOCAL_PORT must be 1024..65535'
    [ -z "$origin" ] || valid_origin "$origin" || die 'KIKO_PUBLIC_ORIGIN 必须是 HTTP(S) 访问地址，不带路径。'
    [ -z "$requested_origin" ] || [ "$origin" = "$requested_origin" ] ||
        die '已有 .env 的 KIKO_PUBLIC_ORIGIN 不同，请编辑配置后再启动。'
    if [ "$host_mode" = yes ] && [ -z "$requested_origin" ]; then
        # The old generated localhost origin is not an explicit public address.
        case $origin in http://localhost:18080|http://127.0.0.1:18080) origin= ;; esac
    elif [ "$host_mode" = no ] && [ -z "$origin" ]; then
        origin="http://localhost:$port"
    fi
    if [ "$host_mode" = no ] && [ -z "$bootstrap_password" ]; then
        case $origin in
            "http://localhost:$port"|"http://127.0.0.1:$port"|"http://[::1]:$port")
                case $bind in 127.0.0.1|::1|'[::1]') bootstrap_password=kiko ;; esac ;;
        esac
    fi
}

random_hex() {
    result=$(LC_ALL=C od -An -v -N "$1" -tx1 /dev/urandom | tr -d '[:space:]')
    [ "${#result}" -eq "$(($1 * 2))" ] || return 1
    printf '%s' "$result"
}

fingerprint_bytes() {
    printf '%s\000%s\000%s\000%s' "$db" "$db_user" "$db_password" "$auth"
}

fingerprint_config() {
    if command -v sha256sum >/dev/null 2>&1; then
        digest=$(fingerprint_bytes | sha256sum) || die '无法计算本地配置指纹。'
    elif command -v openssl >/dev/null 2>&1; then
        digest=$(fingerprint_bytes | openssl dgst -sha256 -r) || die '无法计算本地配置指纹。'
    elif [ -x /usr/bin/shasum ]; then
        digest=$(fingerprint_bytes | /usr/bin/shasum -a 256) || die '无法计算本地配置指纹。'
    else
        die '找不到 SHA256 工具（sha256sum、openssl 或 shasum）。'
    fi
    digest=${digest%% *}
    case $digest in *[!0123456789abcdef]*) die '无法计算本地配置指纹。' ;; esac
    [ "${#digest}" -eq 64 ] || die '无法计算本地配置指纹。'
}

# Each file is completed on the same filesystem before its destination appears.
publish_file() {
    [ ! -e "$1" ] && [ ! -L "$1" ] &&
        ln "$pending" "$1" || die '本地配置已存在或无法安全写入，原文件未覆盖。'
    rm -f "$pending"
    pending=
}

initialize_config() {
    run_step '检查已有数据卷' 20 "$DOCKER" volume ls --format '{{.Name}}' > "$scratch/volumes" ||
        die '无法检查已有 Docker 数据卷。'
    has_volume=no
    if grep -Fqx -- "$volume" "$scratch/volumes"; then has_volume=yes; fi
    if ! exists "$config"; then
        if exists "$root/backend/.env" || exists "$root/backend/backend.local.json" ||
            exists "$root/backend.local.json" || [ -n "${DATABASE_URL:-}${EVENT_HUB_DATABASE_URL:-}${KIKO_CONFIG:-}${KIKO_AUTH_SECRET:-}" ]; then
            die 'existing deployment configuration detected; migrate explicitly, never generate replacement secrets'
        fi
        if exists "$marker" || exists "$runtime" || [ "$has_volume" = yes ]; then
            die 'existing local database/state detected without .env; restore .env from backup'
        fi
        pending=$(mktemp "$state/.env-pending.XXXXXXXX") || die '无法准备本地配置。'
        new_password=$(random_hex 24) && new_auth=$(random_hex 32) && new_xhs=$(random_hex 32) ||
            die '无法生成安全的本地凭据。'
        while IFS= read -r line || [ -n "$line" ]; do
            case $line in
                KIKO_PUBLIC_ORIGIN=*) [ -z "$requested_origin" ] || line="KIKO_PUBLIC_ORIGIN=$requested_origin" ;;
                POSTGRES_PASSWORD=) line="POSTGRES_PASSWORD=$new_password" ;;
                KIKO_AUTH_SECRET=) line="KIKO_AUTH_SECRET=$new_auth" ;;
                KIKO_XHS_RUNTIME_TOKEN=) line="KIKO_XHS_RUNTIME_TOKEN=$new_xhs" ;;
            esac
            printf '%s\n' "$line"
        done < "$root/.env.example" > "$pending"
        publish_file "$config"
        unset new_password new_auth new_xhs
    fi
    load_config
    fingerprint_config
    if exists "$marker"; then
        [ ! -L "$marker" ] && [ -f "$marker" ] && owner_only "$marker" ||
            die '.kiko-local/config.sha256 must be a regular owner-only file.'
        saved_digest=$(LC_ALL=C awk '{sub(/^[[:space:]]+/,"");sub(/[[:space:]]+$/,"");if(length)print}' "$marker")
        [ "$saved_digest" = "$digest" ] ||
            die 'database identity/credentials changed; restore configuration or perform an explicit migration'
    else
        [ "$has_volume" = no ] || die 'unrecognized existing Compose database; restore its .kiko-local state or migrate explicitly'
        pending=$(mktemp "$state/.config-sha.XXXXXXXX") || die '无法准备配置指纹。'
        printf '%s\n' "$digest" > "$pending"
        publish_file "$marker"
    fi
}

initialize_runtime() {
    if ! exists "$runtime"; then
        new_hub=$(random_hex 32) && new_engine=$(random_hex 32) || die '无法生成安全的运行令牌。'
        pending=$(mktemp "$state/.runtime-env.XXXXXXXX") || die '无法准备运行凭据。'
        printf 'KIKO_HUB_TOKEN=%s\nKIKO_ENGINE_TOKEN=%s\n' "$new_hub" "$new_engine" > "$pending"
        publish_file "$runtime"
        unset new_hub new_engine
    fi
    parse_env "$runtime" '.kiko-local/runtime.env' > "$scratch/runtime" || exit 1
    hub_token= engine_token=
    while IFS= read -r item; do
        case ${item%%=*} in
            KIKO_HUB_TOKEN) hub_token=${item#*=} ;;
            KIKO_ENGINE_TOKEN) engine_token=${item#*=} ;;
        esac
    done < "$scratch/runtime"
    [ "$(printf '%s' "$hub_token" | LC_ALL=C wc -c)" -ge 32 ] &&
        [ "$(printf '%s' "$engine_token" | LC_ALL=C wc -c)" -ge 32 ] &&
        [ "$hub_token" != "$engine_token" ] ||
        die '.kiko-local/runtime.env must contain two distinct internal tokens of at least 32 bytes each'
}

lookup_home() {
    if command -v getent >/dev/null 2>&1; then
        getent passwd "$2" | LC_ALL=C awk -F : 'NR==1 {print $6}'
    elif command -v dscacheutil >/dev/null 2>&1; then
        dscacheutil -q user -a "$1" "$2" | LC_ALL=C awk '/^dir: / {sub(/^dir: /,"");print;exit}'
    fi
}

prepare_storage() {
    storage=$(printf '%s\n' "$storage" | LC_ALL=C awk '{sub(/^[[:space:]]+/,"");sub(/[[:space:]]+$/,"");print}')
    [ -n "$storage" ] || storage='~/.kiko'
    case $storage in
        '~'|'~/'*)
            home=${HOME:-}
            if [ -z "$home" ]; then home=$(lookup_home uid "$(id -u)"); fi
            case $home in /*) ;; *) die '无法解析当前用户的家目录。' ;; esac
            case $storage in '~') storage=$home ;; *) storage=$home/${storage#\~/} ;; esac
            ;;
        '~'*)
            named_home=${storage%%/*}
            username=${named_home#\~}
            case $username in
                ''|-*|*[!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-]*)
                    die 'KIKO_STORAGE_LOCAL_ROOT must be absolute or start with ~/' ;;
            esac
            home=$(lookup_home name "$username")
            case $home in /*) ;; *) die '无法解析资产路径指定账户的家目录。' ;; esac
            storage=$home${storage#"$named_home"}
            ;;
    esac
    case $storage in /*) ;; *) die 'KIKO_STORAGE_LOCAL_ROOT must be absolute or start with ~/' ;; esac
    # Remove redundant slashes/dots (without resolving '..' or symlinks). In
    # particular, a trailing slash must not hide a symlink from the check.
    storage=$(printf '%s\n' "$storage" | LC_ALL=C awk -F / '{
        prefix=substr($0,1,2)=="//" && substr($0,3,1)!="/" ? "//" : "/"
        path=""; for(i=1;i<=NF;i++) if ($i!="" && $i!=".") path=path (path=="" ? "" : "/") $i
        print prefix path
    }')
    [ ! -L "$storage" ] || die 'KIKO_STORAGE_LOCAL_ROOT must not be a symlink'
    local_uid=$(id -u)
    local_gid=$(id -g)
    if [ "$sandbox_mode" = podman ] && [ "$local_uid" -eq 0 ]; then
        # The published Engine's node account runs rootless Podman at 1000:1000.
        # An installer logged in as root must not turn the Engine into rootful Podman.
        local_uid=1000
        local_gid=1000
        if [ "$command" = up ]; then
            if ! exists "$storage"; then
                (umask 077; mkdir -p -- "$(dirname -- "$storage")" &&
                    mkdir -m 700 -- "$storage" && chown 1000:1000 -- "$storage") ||
                    die '无法创建 rootless Podman 数据目录；现有服务未停止。'
            fi
            storage_owner=$(stat -f '%u:%g' "$storage" 2>/dev/null) ||
                storage_owner=$(stat -c '%u:%g' "$storage" 2>/dev/null) ||
                die '无法确认 Podman 数据目录的所有者；现有服务未停止。'
            [ "$storage_owner" = 1000:1000 ] ||
                die '旧资产目录不属于 Podman 的 1000:1000 用户。请先沿用 KIKO_SANDBOX_MODE=process，或单独迁移资产目录；现有服务未停止。'
        fi
    fi
    if [ "$command" = up ]; then
        mkdir -p "$storage" && [ -d "$storage" ] && [ -w "$storage" ] && [ -x "$storage" ] ||
            die 'KIKO_STORAGE_LOCAL_ROOT must be a writable directory'
    fi
}

prepare_xhs_activation() {
    xhs_activation_dir=
    [ "$command" = up ] && [ -n "$xhs_token" ] || return 0
    [ -f "$root/tools/local-xhs-watcher.sh" ] || return 0
    [ -f "$root/deploy/local/compose.xiaohongshu-activation.yaml" ] || return 0
    activation=$state/xhs-activation
    actual_storage=$(CDPATH= cd -- "$storage" && pwd -P) || return 0
    case "$activation/" in "$actual_storage/"*) return 0 ;; esac
    case "$actual_storage/" in "$activation/"*) return 0 ;; esac
    if ! exists "$activation"; then mkdir -m 700 "$activation" 2>/dev/null || :; fi
    if [ -d "$activation" ] && [ ! -L "$activation" ] && owner_only "$activation"; then
        xhs_activation_dir=$activation
    fi
}

start_xhs_watcher() {
    [ -n "$xhs_activation_dir" ] || return 0
    # Atomic creation, never follow an entry in the writable mailbox.
    mkdir -m 700 "$xhs_activation_dir/enabled" 2>/dev/null || :
    nohup /bin/sh "$root/tools/local-xhs-watcher.sh" </dev/null >/dev/null 2>&1 &
}

prepare_local_codex() {
    managed_codex=no
    cx_linux_network=
    [ "$command" = up ] || return 0
    cx_host_os=$(uname -s)
    case $cx_host_os in Darwin|Linux) ;; *) return 0 ;; esac
    # Explicitly managed installations keep their own connection and topology.
    # API Codex does not use these overlays.
    [ -z "$codex_ws_url$codex_ws_token" ] || return 0
    [ -f "$root/agent-engine/tools/local-codex-paths.sh" ] || return 0
    case $codex_bridge_port in
        ''|0*|*[!0123456789]*)
            printf '%s\n' '本地 Codex 未装配：工具桥端口无效，其他服务照常启动。' >&2
            return 0 ;;
    esac
    if [ "${#codex_bridge_port}" -gt 5 ] || [ "$codex_bridge_port" -lt 1024 ] || [ "$codex_bridge_port" -gt 65535 ]; then
        printf '%s\n' '本地 Codex 未装配：工具桥端口无效，其他服务照常启动。' >&2
        return 0
    fi
    if command -v lsof >/dev/null 2>&1 && lsof -nP -tiTCP:"$codex_bridge_port" -sTCP:LISTEN >/dev/null 2>&1; then
        if ! "$DOCKER" ps --filter label=com.docker.compose.project=kikonow-local \
                --filter label=com.docker.compose.service=agent-engine --format '{{.Ports}}' |
                grep -Fq "127.0.0.1:$codex_bridge_port->4188/tcp"; then
            printf '%s\n' '本地 Codex 未装配：工具桥端口被占用，其他服务照常启动。' >&2
            return 0
        fi
    fi
    if ! cx_data_root=$(/bin/sh "$root/agent-engine/tools/local-codex-paths.sh" prepare "$root" "$storage"); then
        printf '%s\n' '本地 Codex 未装配：无法准备私有连接目录，其他服务照常启动。' >&2
        return 0
    fi
    if [ "$cx_host_os" = Linux ]; then
        # Native Docker has a host-owned gateway. If the daemon lives in
        # another network namespace or on another host, do not bind a public IP.
        if ! command -v ip >/dev/null 2>&1 ||
            ! run_step '准备本地 Codex 私有连接网络' 20 /bin/sh \
                "$root/agent-engine/tools/local-codex-linux-network.sh" prepare "$cx_data_root" "$DOCKER" > "$scratch/cx-network"; then
            printf '%s\n' '本地 Codex 未装配：需要本机 Linux Docker 的私有网桥，其他服务照常启动。' >&2
            return 0
        fi
        read -r cx_linux_network cx_linux_address < "$scratch/cx-network" || return 0
        [ -n "$cx_linux_network" ] && [ -n "$cx_linux_address" ] || return 0
    fi
    managed_codex=yes
}

start_codex_watcher() {
    [ "$managed_codex" = yes ] || return 0
    [ -f "$root/agent-engine/tools/local-codex-watcher.sh" ] || return 0
    mkdir -m 700 "$cx_data_root/activation/enabled" 2>/dev/null || :
    # The watcher outlives this invocation, including non-interactive start
    # shells. Give just this optional job its own process group.
    /bin/bash -c 'set -m; nohup /bin/sh "$1" </dev/null >/dev/null 2>>"$2" & disown "$!"' \
        sh "$root/agent-engine/tools/local-codex-watcher.sh" "$cx_data_root/watcher-supervisor.log"
}

stop_codex_watcher() {
    [ -f "$root/agent-engine/tools/local-codex-paths.sh" ] || return 0
    data=$(/bin/sh "$root/agent-engine/tools/local-codex-paths.sh" resolve "$root" 2>/dev/null) || return 0
    rmdir "$data/activation/enabled" 2>/dev/null || :
    rm -f -- "$data/activation/requested"
}

# Env -u is shared by macOS and Linux. Only the child loses inherited values for
# keys supplied by dotenv; setting/unsetting these in the shell could overwrite
# its own PATH, readonly variables, or supervisor state.
compose_exec() {
    if [ "$sandbox_mode" = podman ]; then
        set -- -f "$root/deploy/local/compose.podman.yaml" "$@"
    fi
    if [ "$managed_codex" = yes ]; then
        KIKO_LOCAL_CODEX_DATA_ROOT=$cx_data_root
        KIKO_LOCAL_CODEX_CONNECTION_HOST_DIR=$cx_data_root/connection
        KIKO_LOCAL_CODEX_CWD_HOST_ROOT=${cx_data_root%/checkouts/*}/cwd
        KIKO_CODEX_MCP_HOST_PORT=$codex_bridge_port
        export KIKO_LOCAL_CODEX_DATA_ROOT KIKO_LOCAL_CODEX_CONNECTION_HOST_DIR KIKO_CODEX_MCP_HOST_PORT
        export KIKO_LOCAL_CODEX_CWD_HOST_ROOT
        if [ -n "$cx_linux_network" ]; then
            KIKO_LOCAL_CODEX_LINUX_NETWORK=$cx_linux_network
            KIKO_LOCAL_CODEX_LINUX_IP=$cx_linux_address
            export KIKO_LOCAL_CODEX_LINUX_NETWORK KIKO_LOCAL_CODEX_LINUX_IP
            set -- -f "$root/deploy/local/compose.codex-linux.yaml" "$@"
        fi
        set -- -f "$root/deploy/local/compose.codex.yaml" -f "$root/deploy/local/compose.codex-managed.yaml" \
            -f "$root/deploy/local/compose.codex-activation.yaml" -f "$root/deploy/local/compose.codex-cwd.yaml" "$@"
    fi
    if [ -n "$xhs_activation_dir" ]; then
        KIKO_XHS_ACTIVATION_HOST_DIR=$xhs_activation_dir
        export KIKO_XHS_ACTIVATION_HOST_DIR
        set -- -f "$root/deploy/local/compose.xiaohongshu-activation.yaml" "$@"
    fi
    if [ -n "$xhs_token" ]; then
        # Core Compose operations do not load the XHS runtime network. A missing
        # or inaccessible external network must not block the core stack.
        if [ "$compose_include_xhs" = yes ]; then
            set -- -f "$root/deploy/local/compose.xiaohongshu.yaml" "$@"
        else
            # A previously started on-demand broker is deliberately absent
            # from the core service list, not an orphan to remove on up.
            COMPOSE_IGNORE_ORPHANS=true
            COMPOSE_REMOVE_ORPHANS=false
            export COMPOSE_IGNORE_ORPHANS COMPOSE_REMOVE_ORPHANS
        fi
        set -- -f "$root/deploy/local/compose.xiaohongshu-backend.yaml" "$@"
    fi
    if [ -n "$release_compose" ]; then
        set -- -f "$release_compose" "$@"
        if [ "$compose_include_xhs" = yes ] && [ -n "$xhs_token" ]; then
            set -- -f "$release_xhs_compose" "$@"
        fi
        if [ -s "$scratch/release-sandbox" ]; then # Match the image used for preloading, regardless of the overlay's local default.
            KIKO_SANDBOX_IMAGE=$release_sandbox_tag
            export KIKO_SANDBOX_IMAGE
            set -- -f "$scratch/release-sandbox" "$@"; fi
    fi
    set -- "$DOCKER" compose --project-name kikonow-local --project-directory "$root" \
        --env-file "$config" -f "$root/compose.yaml" "$@"
    while IFS= read -r item; do
        key=${item%%=*}
        case $key in
            KIKO_LOCAL_STORAGE_HOST_ROOT|KIKO_LOCAL_UID|KIKO_LOCAL_GID|KIKO_HUB_TOKEN|KIKO_ENGINE_TOKEN|KIKO_LOCAL_FIRST_RUN|KIKO_BOOTSTRAP_PASSWORD|KIKO_HOST_INSTALL|KIKO_LOCAL_BIND|KIKO_LOCAL_PORT|KIKO_PUBLIC_ORIGIN|KIKO_SANDBOX_MODE) ;;
            KIKO_SANDBOX_IMAGE) if [ ! -s "$scratch/release-sandbox" ]; then set -- -u "$key" "$@"; fi ;;
            KIKO_XHS_ACTIVATION_HOST_DIR)
                if [ -z "$xhs_activation_dir" ]; then set -- -u "$key" "$@"; fi ;;
            KIKO_LOCAL_CODEX_DATA_ROOT|KIKO_LOCAL_CODEX_CONNECTION_HOST_DIR|KIKO_LOCAL_CODEX_CWD_HOST_ROOT|KIKO_CODEX_MCP_HOST_PORT)
                if [ "$managed_codex" != yes ]; then set -- -u "$key" "$@"; fi ;;
            KIKO_LOCAL_CODEX_LINUX_NETWORK|KIKO_LOCAL_CODEX_LINUX_IP)
                if [ -z "$cx_linux_network" ]; then set -- -u "$key" "$@"; fi ;;
            COMPOSE_IGNORE_ORPHANS|COMPOSE_REMOVE_ORPHANS)
                if [ -z "$xhs_token" ] || [ "$compose_include_xhs" = yes ]; then set -- -u "$key" "$@"; fi ;;
            *) set -- -u "$key" "$@" ;;
        esac
    done < "$scratch/config"
    KIKO_LOCAL_STORAGE_HOST_ROOT=$storage
    KIKO_LOCAL_UID=$local_uid
    KIKO_LOCAL_GID=$local_gid
    KIKO_LOCAL_BIND=$bind
    KIKO_LOCAL_PORT=$port
    KIKO_PUBLIC_ORIGIN=$origin
    KIKO_SANDBOX_MODE=$sandbox_mode
    export KIKO_LOCAL_STORAGE_HOST_ROOT KIKO_LOCAL_UID KIKO_LOCAL_GID
    export KIKO_LOCAL_BIND KIKO_LOCAL_PORT KIKO_PUBLIC_ORIGIN KIKO_SANDBOX_MODE
    unset KIKO_HUB_TOKEN KIKO_ENGINE_TOKEN KIKO_LOCAL_FIRST_RUN KIKO_BOOTSTRAP_PASSWORD KIKO_HOST_INSTALL
    if [ "$command" = up ]; then
        KIKO_HUB_TOKEN=$hub_token
        KIKO_ENGINE_TOKEN=$engine_token
        export KIKO_HUB_TOKEN KIKO_ENGINE_TOKEN
        if [ "$host_mode" = no ]; then
            KIKO_LOCAL_FIRST_RUN=1
            KIKO_BOOTSTRAP_PASSWORD=$bootstrap_password
            export KIKO_LOCAL_FIRST_RUN KIKO_BOOTSTRAP_PASSWORD
        else
            KIKO_LOCAL_FIRST_RUN=0
            KIKO_BOOTSTRAP_PASSWORD=
            KIKO_HOST_INSTALL=1
            export KIKO_LOCAL_FIRST_RUN KIKO_BOOTSTRAP_PASSWORD KIKO_HOST_INSTALL
        fi
    fi
    exec env "$@"
}

compose_xhs_exec() (
    compose_include_xhs=yes
    compose_exec "$@"
)

# Probe only this Compose project's containers and print fixed diagnostic fields.
# Docker runtime errors may contain arbitrary paths or values; classify, don't echo.
docker_state_snapshot() (
    project=kikonow-local
    ids=$("$DOCKER" ps -aq --filter "label=com.docker.compose.project=$project" 2>/dev/null) || return 1
    [ -n "$ids" ] || return 0
    set -f
    # Docker returns one hex container ID per line. Positional arguments are the
    # only inputs passed through to inspect; never print config, mounts or Env.
    # shellcheck disable=SC2086
    set -- $ids
    for id do
        case $id in ''|*[!0-9a-f]*) return 1 ;; esac
    done
    fmt='{{index .Config.Labels "com.docker.compose.service"}}|{{slice .Id 0 12}}|{{.State.Status}}|{{with index .State "Health"}}{{.Status}}{{else}}none{{end}}|{{.State.ExitCode}}|{{.State.OOMKilled}}|{{.RestartCount}}|{{.HostConfig.RestartPolicy.Name}}|{{.State.StartedAt}}|{{.State.FinishedAt}}|{{json .State.Error}}'
    facts=$("$DOCKER" inspect --type container --format "$fmt" "$@" 2>/dev/null) || return 1
    printf '%s\n' "$facts" | awk -F'|' '
        $1 ~ /^[a-zA-Z0-9_-]+$/ && $2 ~ /^[a-f0-9]+$/ && NF >= 11 {
            message = tolower($11)
            for (i = 12; i <= NF; i++) message = message "|" tolower($i)
            code = "none"
            if (index(message, "alreadyexists") || index(message, "already exists")) code = "runtime_task_already_exists"
            else if (index(message, "permission denied")) code = "runtime_permission_denied"
            else if ($11 != "\"\"") code = "runtime_error"
            printf "event=docker.container_state service=%s container=%s state=%s health=%s exit_code=%s oom_killed=%s restart_count=%s restart_policy=%s started_at=%s finished_at=%s error_code=%s\n", $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,code
        }'
)

docker_recent_stops() (
    until=$(date -u '+%Y-%m-%dT%H:%M:%SZ')
    fmt='{{index .Actor.Attributes "com.docker.compose.service"}}|{{.Actor.ID}}|{{.Action}}|{{.Time}}|{{index .Actor.Attributes "exitCode"}}|{{index .Actor.Attributes "signal"}}'
    events=$("$DOCKER" events --since 24h --until "$until" --filter type=container \
        --filter label=com.docker.compose.project=kikonow-local \
        --filter event=die --filter event=stop --filter event=restart --filter event=oom --filter event=kill \
        --format "$fmt" 2>/dev/null) || return 1
    printf '%s\n' "$events" | awk -F'|' '
        $1 ~ /^[a-zA-Z0-9_-]+$/ && $2 ~ /^[a-f0-9]+$/ && $3 ~ /^(die|stop|restart|oom|kill)$/ && $4 ~ /^[0-9]+$/ {
            exit_code = ($5 ~ /^[0-9]+$/) ? $5 : "none"
            signal = ($6 ~ /^[0-9]+$/) ? $6 : "none"
            printf "event=docker.container_event service=%s container=%s action=%s time_unix=%s exit_code=%s signal=%s\n", $1,substr($2,1,12),$3,$4,exit_code,signal
        }'
)

compose_diagnostics() {
    run_step 'Docker container diagnostics' 8 docker_state_snapshot ||
        printf '%s\n' 'Docker container diagnostics unavailable.' >&2
    run_step 'Recent Docker stop events' 5 docker_recent_stops ||
        printf '%s\n' 'Recent Docker stop events unavailable.' >&2
}

compose_step() {
    label=$1
    budget=$2
    shift 2
    if run_step "$label" "$budget" compose_exec "$@"; then
        return 0
    fi
    case $1 in
        up|stop|down) compose_diagnostics ;;
    esac
    die 'Local startup failed. Check Docker Compose availability, ports and service logs; no data was deleted.'
}

start_xhs_runtime() {
    network=kikonow-local-xhs-instances
    if ! run_step '检查小红书私有连接网络' 15 "$DOCKER" network inspect "$network" >/dev/null; then
        run_step '准备小红书私有连接网络' 15 "$DOCKER" network create "$network" >/dev/null ||
            return $?
    fi
    xhs_image='xpzouying/xiaohongshu-mcp@sha256:4fd9e4d0e8ca0005209df8c88325f31b061e353395b8cf77672902b721734550'
    if ! run_step '检查小红书连接器镜像' 15 "$DOCKER" image inspect "$xhs_image" >/dev/null; then
        run_step '下载锁定版本的小红书连接器' 240 "$DOCKER" pull "$xhs_image" || return $?
    fi
    if [ -z "$release_compose" ]; then
        run_step '构建小红书连接管理服务' 900 compose_xhs_exec build xhs-runtime || return $?
    fi
    run_step '启动小红书连接管理服务' 80 compose_xhs_exec up -d --no-build --no-deps --wait --wait-timeout 60 xhs-runtime
}

retry_xhs_runtime() {
    [ -n "$xhs_token" ] ||
        die '此安装尚未配置小红书。可在下次计划中的正常启停配置；此命令不会改 .env 或重启主服务。'
    # Compare with the running Backend. Do not put a token on the command line,
    # print it, or accept a .env edit as evidence of active runtime wiring.
    printf '%s\n' "$xhs_token" > "$scratch/xhs-token"
    run_step '核对运行中的 Backend 已接入小红书' 15 compose_exec exec -T backend sh -ec '
        IFS= read -r expected
        [ "${KIKO_XHS_RUNTIME_URL:-}" = http://xhs-runtime:18160 ]
        [ "${KIKO_XHS_RUNTIME_TOKEN:-}" = "$expected" ]
    ' < "$scratch/xhs-token" ||
        die '运行中的 Backend 未接入当前小红书配置。请在下次计划中的正常启停使配置生效；未重启主服务。'
    if [ "$("$DOCKER" inspect -f '{{.State.Health.Status}}' kikonow-local-xhs-runtime-1 2>/dev/null)" = healthy ]; then
        return 0
    fi
    start_xhs_runtime ||
        die '小红书管理服务仍不可用；请检查 Docker 网络或镜像后重试 ./start.sh xhs。主服务未重启。'
}

local_first_run() {
    if ! run_step '检查本地首次初始化' 45 compose_exec exec -T backend /app/backend local-first-run > "$scratch/first-run"; then
        printf '%s\n' '本地首次初始化未完成，可正常打开工作台注册或登录。' >&2
        return 0
    fi
    {
        IFS= read -r login || return 0
        IFS= read -r initial_password || initial_password=
    } < "$scratch/first-run"
    case $login in ''|*[!0123456789abcdef]*) return 0 ;; esac
    [ "${#login}" -eq 64 ] || return 0
    launch="$origin/login#local-first-run=$login"
    if [ -n "$initial_password" ]; then
        password_file=$(mktemp "$state/initial-password.XXXXXXXX") || die '无法保存首次登录密码。'
        printf '%s\n' "$initial_password" > "$password_file"
        printf '初始密码保存在仅部署者可读的文件：%s\n' "$password_file"
    fi
    # Only a successful empty-database bootstrap emits a short-lived link.
    # On headless hosts keep the token out of unattended service logs.
    case $(uname -s) in
        Darwin) open "$launch" >/dev/null 2>&1 && return 0 ;;
        Linux)
            if [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] && command -v xdg-open >/dev/null 2>&1; then
                xdg-open "$launch" >/dev/null 2>&1 & return 0
            fi ;;
    esac
    link_file=$(mktemp "$state/first-login.XXXXXXXX") || die '无法保存首次登录链接。'
    printf '%s\n' "$launch" > "$link_file"
    printf '首次登录链接已保存到仅部署者可读的文件：%s\n' "$link_file"
}

warm_podman_sandbox_keepid() (
    compose_exec run --rm -T --no-deps --entrypoint sh agent-engine -ec '
        mkdir -p -- "${XDG_RUNTIME_DIR:-/tmp/kiko-podman}"
        # Creation alone does not prove the host can actually exec a process.
        podman run --rm --pull=never --network=none --userns=keep-id:uid=1000,gid=1000 --user=1000:1000 \
            --entrypoint /bin/sh "$1" -ec "test -w /tmp"
    ' sh "$1"
)

load_local_podman_sandbox() (
    ref=${1:-localhost/kikonow/sandbox:local}
    desired=$("$DOCKER" image inspect --format '{{.Id}}' "$ref" 2>/dev/null || :)
    loaded=$(compose_exec run --rm -T --no-deps --entrypoint sh agent-engine -ec '
        mkdir -p -- "${XDG_RUNTIME_DIR:-/tmp/kiko-podman}"
        podman image inspect --format "sha256:{{.Id}}" -- "$1" 2>/dev/null || true
    ' sh "$ref" 2>/dev/null | tr -d '\r\n' || :)
    if [ -z "$desired" ] || [ "$desired" != "$loaded" ]; then
        "$DOCKER" save "$ref" | compose_exec run --rm -T --no-deps --entrypoint sh agent-engine -ec '
            mkdir -p -- "${XDG_RUNTIME_DIR:-/tmp/kiko-podman}"
            podman load -q
        '
    fi
    warm_podman_sandbox_keepid "$ref"
)

prepare_podman_sandbox_image() {
    if [ -n "${release_sandbox_ref:-}" ]; then
        run_step '标记已下载的沙箱镜像' 20 "$DOCKER" tag "$release_sandbox_ref" "$release_sandbox_tag" ||
            die '无法准备已发布的沙箱镜像。'
        run_step '装载并预热 Podman 沙箱镜像' 300 load_local_podman_sandbox "$release_sandbox_tag" ||
            die '无法装载或运行 Podman 沙箱；检查上方 Docker/Podman 错误，现有服务未停止。'
        return
    fi
    if [ -z "$sandbox_image" ] || [ "$sandbox_image" = localhost/kikonow/sandbox:local ]; then
        run_step '构建 Podman 沙箱镜像' 600 "$DOCKER" build --target sandbox \
            -f "$root/agent-engine/Dockerfile" -t localhost/kikonow/sandbox:local "$root" ||
            die 'Podman 沙箱镜像构建失败。'
        run_step '装载并预热 Podman 沙箱镜像' 300 load_local_podman_sandbox ||
            die '无法装载或运行 Podman 沙箱；检查上方 Docker/Podman 错误，现有服务未停止。'
        return 0
    fi
    run_step '准备并预热 Podman 沙箱镜像' 300 compose_exec run --rm -T --no-deps --entrypoint sh agent-engine -ec '
        mkdir -p -- "${XDG_RUNTIME_DIR:-/tmp/kiko-podman}"
        podman image exists "$1" || podman pull --quiet "$1"
        # Creation alone does not prove the host can actually exec a process.
        podman run --rm --pull=never --network=none --userns=keep-id:uid=1000,gid=1000 --user=1000:1000 \
            --entrypoint /bin/sh "$1" -ec "test -w /tmp"
    ' sh "$sandbox_image" || die '无法启动 Podman 沙箱；检查上方 Docker/Podman 错误，现有服务未停止。'
}

start_services() {
    if [ "$has_volume" = yes ]; then
        # Check the existing volume before stopping any service. The old mount
        # put PG_VERSION at the volume root, PostgreSQL 18 uses 18/docker/.
        run_step '检查 PostgreSQL 数据卷版本' 180 compose_exec run --rm -T --no-deps --entrypoint sh postgres -ec '
            for file in /var/lib/postgresql/PG_VERSION /var/lib/postgresql/data/PG_VERSION /var/lib/postgresql/*/docker/PG_VERSION; do
                [ -f "$file" ] || continue
                [ "$file" = "$PGDATA/PG_VERSION" ] && [ "$(cat "$file")" = "$PG_MAJOR" ] || exit 1
            done
        ' || die '无法确认现有数据卷兼容 PostgreSQL 18。旧版本请先按 docs/deployment.md 备份并迁移。现有服务未停止。'
    fi
    if [ "$source_build" = no ]; then
        select_release
        revision=$selected_version
    else
        build_source_images
    fi
    if [ "$sandbox_mode" = podman ]; then
        prepare_podman_sandbox_image
    fi
    compose_step '等待旧 Engine 停稳' 110 stop --timeout 90 agent-engine
    compose_step '等待旧 Event Hub 退出' 45 stop --timeout 25 event-hub
    compose_step '等待旧 Backend 退出' 45 stop --timeout 25 backend
    compose_step '启动 PostgreSQL' 180 up -d --no-build --wait --wait-timeout 120 postgres
    compose_step 'Event Hub 独立迁移数据库' 680 run --pull never --rm --no-deps event-hub migrate
    compose_step '启动新版 Backend、Event Hub' 360 up -d --no-build --wait --wait-timeout 180 backend event-hub
    if [ "$host_mode" = yes ]; then
        compose_step '初始化服务器默认设置（不创建账号）' 45 exec -T backend /app/backend host-install-init
    fi
    compose_step '同步官方资源和员工模板' 90 run --pull never --rm --no-deps template-catalog
    compose_step '启动 Engine 并等待注册' 210 up -d --no-build --wait --wait-timeout 180 --no-deps agent-engine
    if [ "$source_build" = no ]; then
        # Scratch lives on the same filesystem. Keep XHS on the same batch.
        cp "$scratch/selected-release" "$scratch/active-release" &&
            mv "$scratch/active-release" "$state/release" || die '无法记录当前镜像批次。'
    else
        rm -f "$state/release"
    fi
    start_xhs_watcher
    start_codex_watcher
    address=${origin:-http://<服务器IP>:$port}
    printf '已就绪 %s · 版本 %s\n' "$address" "$revision"
    if [ "$host_mode" = yes ]; then
        printf '%s\n' '服务器模式不开设默认账号，请通过工作台注册首个管理员。'
    else
        local_first_run
    fi
}

build_source_images() {
    revision='源码归档'
    if exists "$root/.git"; then
        run_step '确认构建版本' 10 git rev-parse --short HEAD > "$scratch/revision" ||
            die '无法确认 Git 构建版本，当前服务未被停止。'
        revision=$(cat "$scratch/revision")
        run_step '检查工作区版本' 10 git status --porcelain > "$scratch/git-status" ||
            die '无法检查 Git 工作区，当前服务未被停止。'
        if [ -s "$scratch/git-status" ]; then revision="${revision}（含本地改动）"; fi
    fi
    compose_step '构建 Web、Backend、Event Hub 和 Engine' 1800 build backend event-hub agent-engine

}

argument_error() {
    usage >&2
    printf '%s\n' "$1" >&2
    exit 2
}

options=yes
expect_version=no
expect_origin=no
expect_port=no
for argument do
    if [ "$expect_port" = yes ]; then
        case $argument in ''|*[!0123456789]*) argument_error '--port 需要数字端口' ;; esac
        requested_port=$argument
        expect_port=no
        continue
    fi
    if [ "$expect_origin" = yes ]; then
        valid_origin "$argument" || argument_error "--origin 需要完整 HTTP(S) 地址，不带路径"
        requested_origin=$argument
        expect_origin=no
        continue
    fi
    if [ "$expect_version" = yes ]; then
        release_version=$argument
        valid_release_version "$release_version" || argument_error "版本须为 vX.Y.Z 或完整的 Git SHA"
        expect_version=no
        continue
    fi
    case $options:$argument in
        yes:-h|yes:--help) usage; exit 0 ;;
        yes:--update) update=yes; continue ;;
        yes:--build) source_build=yes; continue ;;
        yes:--host) host_mode=yes; continue ;;
        yes:--origin) expect_origin=yes; continue ;;
        yes:--port) expect_port=yes; continue ;;
        yes:--version) expect_version=yes; continue ;;
        yes:--) options=no; continue ;;
    esac
    case $argument in
        init|up|restart|down|status|logs|xhs)
            [ "$command_seen" = no ] || argument_error '只接受一个启动命令。'
            command=$argument
            command_seen=yes ;;
        *) argument_error '无效的启动命令或选项。' ;;
    esac
done

[ "$expect_port" = no ] || argument_error '--port 缺少端口'
[ "$expect_origin" = no ] || argument_error '--origin 缺少地址'
if [ -n "$requested_origin" ]; then
    [ "$host_mode" = yes ] || argument_error '--origin 需与 --host 同用'
    case $command in init|up|restart) ;; *) argument_error '--origin 只适用于 init、up 或 restart' ;; esac
fi
[ "$expect_version" = no ] || argument_error '--version 缺少版本'
[ -z "$release_version" ] || { [ "$source_build" = no ] && [ "$update" = no ]; } ||
    argument_error '--version 不能与 --build 或 --update 同用'
case $command in
    up|restart) ;;
    *) [ "$update" = no ] && [ "$source_build" = no ] && [ -z "$release_version" ] ||
        argument_error '版本选项仅适用于 up 和 restart' ;;
esac

case $command in
    init|up|down|restart|xhs) acquire_lock ;;
esac
if exists "$state/host-mode"; then
    [ -f "$state/host-mode" ] && [ ! -L "$state/host-mode" ] && owner_only "$state/host-mode" ||
        die '服务器模式标记不是有效的私有文件。'
    host_mode=yes
elif [ "$host_mode" = yes ]; then
    case $command in init|up|restart) printf '%s\n' host > "$state/host-mode" ;; esac
fi

if [ "$source_build" = yes ] && { [ "$update" = yes ] || [ "$command" = restart ]; }; then
    if exists "$root/.git"; then
        run_step '拉取当前分支' 120 git pull --ff-only --no-rebase ||
            die '拉取代码失败，当前服务未被停止。可运行 ./start.sh 构建当前工作区。'
        # Retain the lock across exec. The new launcher checks its PID and the
        # owner-only lock record before adopting it.
        KIKO_LOCAL_UPDATE_LOCK_PID=$$
        export KIKO_LOCAL_UPDATE_LOCK_PID
        set -- up --build
        [ "$host_mode" = no ] || set -- "$@" --host
        [ -z "$requested_origin" ] || set -- "$@" --origin "$requested_origin"
        [ -z "$requested_port" ] || set -- "$@" --port "$requested_port"
        exec "$root/start.sh" "$@"
    elif [ "$update" = yes ]; then
        die '--update 需要 Git 工作区。可运行 ./start.sh 构建当前源码。'
    fi
    command=up
fi

[ "$command" != restart ] || command=up

case $command in
    init|up) ensure_docker 1 ;;
    *) ensure_docker 0 ;;
esac

case $command in
    init|up|down|xhs) scratch_base=$state ;;
    *) scratch_base=/tmp ;;
esac
scratch=$(mktemp -d "$scratch_base/.kiko-launch.XXXXXXXX") || die '无法准备启动器临时目录。'
case $command in
    init|up) initialize_config; initialize_runtime ;;
    *) load_config ;;
esac

if [ "$command" = init ]; then
    printf '%s\n' '本地配置已就绪。'
    exit 0
fi

prepare_storage
prepare_local_codex
prepare_xhs_activation
case $command in
    up) start_services ;;
    xhs)
        if [ -f "$state/release" ]; then
            validate_release "$state/release" || die "已记录的镜像批次无效。"
            configure_release "$state/release"
        fi
        retry_xhs_runtime ;;
    down)
        if [ -d "$state/xhs-activation" ] && [ ! -L "$state/xhs-activation" ]; then
            rmdir "$state/xhs-activation/enabled" 2>/dev/null || :
            rm -f "$state/xhs-activation/requested"
        fi
        compose_include_xhs=yes compose_step 'Compose down' 180 --profile maintenance down
        stop_codex_watcher ;;
    status) compose_include_xhs=yes compose_step 'Compose status' 180 ps ;;
    logs) compose_diagnostics; compose_include_xhs=yes compose_step 'Compose logs' 180 logs --tail 100 ;;
esac
