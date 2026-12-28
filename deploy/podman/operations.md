# Docker 内嵌 Podman 的生产限额

适用 Linux cgroup v2、systemd 管理的 Docker、私有 cgroup 命名空间、未重映射的 Engine UID 1000。只对启用此配置的 Engine 生效。原生 Podman 使用自身 cgroup 管理。Docker Desktop 和未安装本服务的本地嵌套模式仅有外层总限额。

## 安装与升级

1. 核对 `docker info` 的 cgroup 驱动、版本和 Engine 容器名。每个实例使用独立服务和套接字。两个 systemd 文件中的实例名、UID 和路径需与实际部署一致。宿主无需建立同名用户，套接字通过数字 UID 授权。启用后核对 `stat -c '%u %a' /run/kiko-sandbox/placement.sock` 输出为 `1000 600`。
2. 将 `cgroup_broker.py` 以 root 所有、权限 0644 安装在 `/usr/local/lib/kiko-sandbox/`，将 `kiko-sandbox.socket` 和 `kiko-sandbox.service` 安装到 `/etc/systemd/system/`。运行 `systemctl daemon-reload` 和 `systemctl enable --now kiko-sandbox.socket`。升级已安装的脚本后重启对应服务。
3. 先停接新请求，核对所有在途轮次、后台命令、未确认工具、产物和排队输入，备份配置、存储和数据库，停稳旧 Engine。先更新支持 `start_failed` 的 Backend，再用相同发布版本更新 Engine 和 sandbox 镜像。将 `compose.limits.yaml` 合并到生产 Podman 覆盖配置。不要将 Docker 套接字或可写宿主 cgroup 挂载到 Engine 或沙箱。
4. Engine 启动时读取 `KIKO_SANDBOX_CGROUP_SOCKET`。配置后探测失败会暂停接单。每次启动经本地 Unix 套接字请求放置，宿主根据内核提供的 PID、UID 和指定 Docker 实例的实际 scope 核验来源。宿主把 Engine 放入独立子组，在同一总上限下为每次 Podman 启动创建叶子组。启动进程、conmon、init、Runner 及工具合计最多 256 个任务、2 GiB 内存。宿主在后续探测时移除空组。Engine 复查 init 所在组和两个实际限额后才会上报就绪。
5. 保留原环境和账本，重建物理实例后旧 nproc 才会消失。核对业务就绪、心跳、真实容器的 `/proc/PID/limits`、`/proc/PID/cgroup`、子组 `pids.max` 与 `memory.max`、父组 `pids.events` 和应用失败事件。未决工具回执需人工对账，禁止自动重放。

## 回归与回退

Linux 测试机需预装 rootless Podman 和 catatonit，沙箱镜像需自带 Python。运行 `systemd-run --user --scope -p Delegate=yes python3 -B deploy/podman/test_placement.py IMAGE`。该测试在临时委派的子树中启动三个离线沙箱，验证总任务数超过 256、独立限额、进程回收和子进程启动。另运行 Engine 的 `TestPodmanEarlyExitFencesOnlyFailedBoot` 与 Backend 真实数据库的 `TestPodmanStartFailureRetainsAssignment`。

回退时先停止分配并停稳新 Engine，再恢复原镜像摘要和 Compose 配置，核验旧实例的健康状态。只有停用所有依赖该套接字的 Engine 后才可停用宿主服务。本修复无数据库结构迁移，恢复旧实现会重新引入共享 nproc 风险。
