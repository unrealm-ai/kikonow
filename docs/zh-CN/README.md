<h1 align="center">
  <a href="https://www.kikoteam.com/"><img src="../../web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKO · KIKONOW
</h1>

<p align="center">
  开源自托管的企业级 AI 员工平台，云端沙箱 Harness 执行，主动推进长周期任务，一键接入企业 ERP、CRM、IM 等系统。
</p>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikonow/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikonow?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikonow/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikonow/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="../../backend/go.mod"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.27+" /></a>
  <a href="../../web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="Supported platforms: macOS, Linux, Docker" />
</p>

<p align="center">
  <a href="../../README.md">English</a> ·
  <b>简体中文</b> ·
  <a href="../zh-TW/README.md">繁體中文</a> ·
  <a href="../ja-JP/README.md">日本語</a> ·
  <a href="../ko-KR/README.md">한국어</a> ·
  <a href="../ar-SA/README.md">العربية</a> ·
  <a href="../vi-VN/README.md">Tiếng Việt</a>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/">在线体验</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="https://www.kikoteam.com/templates/">员工模板</a> ·
  <a href="https://www.kikoteam.com/docs/">在线文档</a> ·
  <a href="../deployment.md">部署指南</a> ·
  <a href="https://github.com/unrealm-ai/kikonow/issues">Issues</a>
</p>

<p align="center">
  <img src="../assets/readme/preview-carousel-zh.webp" alt="KIKONOW 界面预览：统一工作台首页、云端沙箱全屏工作台、长周期任务拍板、AI 员工广场、企业 MCP 插件生态、分场景权限能力包与多端企业 IM 接入" width="100%" />
</p>


## 核心能力

| 能力 | 说明 | 相关文档 |
| --- | --- | --- |
| **云端 Harness 沙箱** | 企业级 Harness 环境隔离，安全可信，云端 7×24 小时在岗，无须个人办公电脑接入 | [核心概念](https://www.kikoteam.com/docs/core-concepts/) · [执行模式](../../sandbox-runner/docs/execution-modes.md) |
| **内置多种 Harness** | 原生内置 Pi、Codex、Claude Code、AGY 和 WorkBuddy 等多种主流 Harness 引擎 | [内置引擎](../../agent-engine/docs/builtin-claude-code.md) · [Skill 与 MCP](https://www.kikoteam.com/docs/skills-and-mcp/) |
| **主动推进长周期任务** | 通过任务卡交接与推进，把跨天、跨人、多系统交互的长周期任务推进至解决 | [人机协同](https://www.kikoteam.com/docs/human-in-the-loop/) · [协同指南](../guides/channels-and-collaboration.md) |
| **集成多种企业 IM** | 原生集成飞书、钉钉、企业微信等多种企业 IM，主动长连接接入，支持私聊、群聊与跨群协同 | [IM 渠道](https://www.kikoteam.com/docs/im-channels/) · [接入指南](../guides/channels-and-collaboration.md) |
| **内置丰富解决方案，开箱即用** | 覆盖经营、内容运营、客户跟进、研发交付、电商等高频场景的岗位模板 | [员工模板](https://www.kikoteam.com/templates/) · [能力配置](../guides/employees-and-capabilities.md) |
| **按场景拆权限，管住工具边界** | 员工能力包按「私聊 / 群聊 / 触发器」分别限定权限范围，全流程 Trace 回放 | [安全与治理](https://www.kikoteam.com/docs/security-governance/) · [SECURITY.md](../../SECURITY.md) |



## 快速开始

### 方式一：本地启动（macOS / Linux）

```bash
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

### 方式二：服务器部署

```bash
./start.sh --host
```

<details>
<summary>常用 <code>./start.sh</code> 命令、部署细节与 GHCR 镜像清单</summary>

| 命令 | 说明 |
| --- | --- |
| `./start.sh` / `./start.sh up` | 拉取最新验收通过的完整镜像批次并启动 |
| `./start.sh --version v1.2.3` | 启动指定标签版本（也支持完整 Git SHA） |
| `./start.sh --host` | 服务器模式启动（不自动建号，默认 Podman 沙箱） |
| `./start.sh up --build` | 开发时从当前本地源码构建镜像 |
| `./start.sh status` | 查看各容器运行与健康检查状态 |
| `./start.sh logs` | 查看容器退出码、OOM、重启次数、错误分类与服务日志 |
| `./start.sh down` | 停止容器（保留数据库卷与 `~/.kiko` 数据目录） |

**GHCR 双架构镜像（`linux/amd64` + `linux/arm64`）：**

| 镜像 | 内容 |
| --- | --- |
| `ghcr.io/unrealm-ai/kikonow/backend` | Backend 服务与 Web 前端静态资源 |
| `ghcr.io/unrealm-ai/kikonow/event-hub` | Event Hub 服务与内嵌 PostgreSQL 迁移 |
| `ghcr.io/unrealm-ai/kikonow/agent-engine` | Agent Engine、Pi / Codex / Claude Code 运行时、`kiko` CLI、rootless Podman 与 Sandbox Runner |
| `ghcr.io/unrealm-ai/kikonow/sandbox` | Podman 模式专用的独立 Sandbox Runner 与 builtin-mcp 镜像 |
| `ghcr.io/unrealm-ai/kikonow/xhs-runtime` | 可选小红书运行时镜像（按需拉起） |

版本标签与发布规范见 [docs/spec/tagged-multiarch-release.md](../spec/tagged-multiarch-release.md)。

</details>

---

## 系统架构
![KIKONOW 系统架构图](../architecture/assets/architecture-zh.png)

> 更多设计文档：[整体架构速览](../architecture/README.md) · [领域模型](../architecture/domain-model.md) · [会话生命周期](../architecture/conversation-lifecycle.md) · [功能状态与路线图](../README.md#功能状态)

---

## 社区与支持

- **文档与站点**：[kikoteam.com](https://www.kikoteam.com/) · [在线文档](https://www.kikoteam.com/docs/) · [官方博客](https://www.kikoteam.com/blog/) · [仓库文档索引](../README.md) · [天使企业共创计划](https://www.kikoteam.com/angel/)
- **问题反馈**：Bug 报告和功能建议欢迎直接提 **[GitHub Issues](https://github.com/unrealm-ai/kikonow/issues)**。
- **用户交流群**：微信扫码加入 **KIKONOW 官方用户群 1**（自托管实例可在 **平台管理 → 站点配置** 中自定义交流群二维码与联系方式）：

<p align="center">
  <img src="../../web/public/brand/community-group-qr.jpg" alt="KIKONOW 官方用户群1（微信/企业微信扫码加入）" width="260" />
</p>

<a href="https://github.com/unrealm-ai/kikonow/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikonow" alt="KIKONOW 贡献者" />
</a>

<p align="center">
  <a href="https://star-history.com/#unrealm-ai/kikonow&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" width="840" />
    </picture>
  </a>
</p>

## 开源协议

本项目基于 **[KIKO Open Source License（Apache License 2.0 附加商业限制条款）](../../LICENSE)** 发布：个人学习研究、企业内部自托管、以及为单一客户内部自用提供私有化部署均免费许可；未经书面授权，禁止将本项目或其衍生版本作为多租户 SaaS / 托管云对外商业运营，且禁止移除或篡改 `KIKO`（`KIKONOW`）品牌标识与版权声明。第三方许可见 [NOTICE](../../NOTICE)。
