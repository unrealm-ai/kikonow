#!/bin/sh
# Consume one acceptance pointer. Per-service :latest tags aren't atomic.
release_registry=ghcr.io/unrealm-ai/kikoteam
release_apps='backend event-hub agent-engine sandbox xhs-runtime'

valid_release_version() {
    [ "${#1}" -le 128 ] &&
        printf '%s\n' "$1" | LC_ALL=C grep -Exq '([0-9a-f]{40}|v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))'
}

read_remote_release() {
    tag=verified-deploy
    if [ -n "$release_version" ]; then
        tag=accepted-$(printf '%s' "$release_version" | openssl dgst -sha256 -r | cut -d' ' -f1)
    fi
    template='{{index .Manifest.Annotations "org.opencontainers.image.version"}} {{index .Manifest.Annotations "org.opencontainers.image.revision"}} {{index .Manifest.Annotations "io.kikoteam.launcher-contract"}}'
    template=$template'{{range .Manifest.Manifests}}{{if .Platform}}{{if eq .Platform.OS "linux"}} {{.Platform.Architecture}}{{end}}{{end}}{{end}}'
    for app in $release_apps; do
        template=$template' {{index .Manifest.Annotations "io.kikoteam.'"$app"'"}}'
    done
    run_step '读取 GHCR 完整发布批次' 45 "$DOCKER" buildx imagetools inspect --format "$template" "$release_registry/backend:$tag" > "$scratch/remote-release"
}

validate_release() {
    [ -f "$1" ] && [ ! -L "$1" ] || return 1
    # Metadata is data, not shell. Only permit a fixed number of validated tokens.
    LC_ALL=C awk '
        NR > 1 { exit 1 }
        NF < 9 || NF > 10 { exit 1 }
        $3 != "start-v1" { exit 1 }
        $2 !~ /^[0-9a-f]+$/ || length($2) != 40 { exit 1 }
        {
            for (i=4; i<=NF-5; i++)
                if ($i !~ /^(amd64|arm64)$/ || seen[$i]++) exit 1
            for (i=NF-4; i<=NF; i++)
                if ($i !~ /^sha256:[0-9a-f]+$/ || length($i) != 71) exit 1
            valid=1
        }
        END { if (!valid) exit 1 }
    ' "$1" || return 1
    IFS=' ' read -r manifest_version rest < "$1" || [ -n "$manifest_version" ] || return 1
    valid_release_version "$manifest_version" || return 1
    [ -z "$release_version" ] || [ "$manifest_version" = "$release_version" ]
}

configure_release() {
    selected_version=$(awk '{print $1}' "$1")
    release_native=$("$DOCKER" info --format '{{.Architecture}}') || die '无法识别 Docker 架构。'
    case $release_native in
        x86_64|amd64) release_native=amd64 ;;
        aarch64|arm64) release_native=arm64 ;;
        *) die '预构建镜像支持 AMD64 和 ARM64。' ;;
    esac
    release_platform=$(awk -v arch="$release_native" '{
        for(i=4;i<=NF-5;i++) { if ($i == arch) {print arch; exit} if ($i=="amd64") compat=1 }
        if (arch=="arm64" && compat) print "amd64"
    }' "$1")
    [ -n "$release_platform" ] || die '该批次没有当前 Docker 架构的镜像。'
    release_platform=linux/$release_platform
    if [ "$release_platform" = linux/amd64 ] && [ "$release_native" = arm64 ]; then
        printf '%s\n' '此旧版本只有 AMD64 镜像，将使用 Docker 的 AMD64 仿真。' >&2
    fi
    release_compose=$scratch/compose.release.yaml
    release_xhs_compose=$scratch/compose.release-xhs.yaml
    release_refs=$scratch/release-images
    : > "$release_refs"
    : > "$scratch/release-sandbox"
    release_sandbox_ref=
    release_sandbox_tag=
    printf 'services:\n' > "$release_compose"
    printf 'services:\n' > "$release_xhs_compose"
    col=0
    for app in $release_apps; do
        digest=$(awk -v i="$col" '{print $(NF-4+i)}' "$1")
        ref=$release_registry/$app@$digest
        printf '%s\n' "$ref" >> "$release_refs"
        col=$((col+1))
        case $app in
            sandbox)
                if [ "$sandbox_mode" = podman ] &&
                    { [ -z "$sandbox_image" ] || [ "$sandbox_image" = localhost/kikoteam/sandbox:local ]; }; then
                    release_sandbox_ref=$ref
                    # A content-specific local name permits Docker save / Podman load
                    # without credentials or retagging the image of a live engine.
                    release_sandbox_tag=localhost/kikoteam/sandbox:${digest#sha256:}
                    printf "  agent-engine:\n    environment:\n      KIKO_SANDBOX_IMAGE: '%s'\n" "$release_sandbox_tag" >> "$scratch/release-sandbox"
                fi
                ;;
            xhs-runtime)
                printf '  %s:\n    image: %s\n    platform: %s\n' "$app" "$ref" "$release_platform" >> "$release_xhs_compose" ;;
            *)
                printf '  %s:\n    image: %s\n    platform: %s\n' "$app" "$ref" "$release_platform" >> "$release_compose"
                if [ "$app" = backend ]; then
                    printf '  template-catalog:\n    image: %s\n    platform: %s\n' "$ref" "$release_platform" >> "$release_compose"
                fi ;;
        esac
    done
}

pull_release_image() {
    if "$DOCKER" pull --platform "$release_platform" "$1"; then
        return 0
    fi
    printf '[重试] 拉取 %s\n' "$1" >&2
    sleep 2
    "$DOCKER" pull --platform "$release_platform" "$1"
}

release_images_ready() {
    while IFS= read -r ref; do
        found=$("$DOCKER" image inspect --format '{{.Os}}/{{.Architecture}}' "$ref" 2>/dev/null) || found=
        [ "$found" = "$release_platform" ] && continue
        [ "$1" = pull ] || return 1
        run_step "拉取 $ref" 1200 pull_release_image "$ref" || return 1
    done < "$release_refs"
}

select_release() {
    selected=$scratch/selected-release
    if [ -n "$release_version" ]; then
        release_error='指定版本不可用或不兼容当前启动脚本，未停止现有服务。'
    else
        release_error='没有可用且兼容当前启动脚本的完整 GHCR 发布批次。若镜像私有，请先 docker login ghcr.io；现有服务未被停止。'
    fi
    if read_remote_release && validate_release "$scratch/remote-release"; then
        configure_release "$scratch/remote-release"
        if release_images_ready pull; then
            cp "$scratch/remote-release" "$selected"
            return
        fi
        release_error="发布批次 $selected_version 的镜像拉取失败。请检查上方 Docker 错误后重试，现有服务未被停止。"
    fi
    [ -z "$release_version" ] && validate_release "$state/release" || die "$release_error"
    configure_release "$state/release"
    release_images_ready cached || die '上次成功的镜像批次在本机不齐全，未停止现有服务。'
    cp "$state/release" "$selected"
    printf '远程批次不可用，使用上次成功的完整版本 %s。\n' "$selected_version" >&2
}
