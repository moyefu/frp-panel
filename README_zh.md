# FRP-Panel (moyefu Fork)

本仓库是 [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel) 的二开分支（已合并上游 v2 至 `0faaaca`），用于在一个 Web 控制台里管理 frp 内网穿透、WireGuard 设备组网与节点上的 JavaScript Worker 函数。

- **上游仓库**：[VaalaCat/frp-panel](https://github.com/VaalaCat/frp-panel)
- **上游文档**：[中文文档](https://vaala.cat/frp-panel/) · [快速开始](https://vaala.cat/frp-panel/v2/getting-started/quickstart) · [v1 → v2 迁移指南](https://vaala.cat/frp-panel/v2/getting-started/migration) · [English Docs](https://vaala.cat/frp-panel/en/)
- **本分支镜像**：`ghcr.io/moyefu/frp-panel`
- **本分支发布**：[GitHub Releases](https://github.com/moyefu/frp-panel/releases)（提供全量版 `frp-panel` 与精简版 `frp-panel-agent`）
- **相关文档**：[OpenAPI 3.0.3 接口文档（可导入 Apifox）](./openapi.yaml) · [构建与发布说明](./git-README.md)
- **旧版备份**：v1 分支保留在 `v1-backup`（`ee5b367`）

[English](./README.md) | 中文

---

## 相对上游的主要改动（按 Tag 分块）

以下仅列出在 [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel) 基础上新增或修改的内容，按版本倒序排列。

### `v0.2.4`

- **面板右上角动态 GitHub 仓库按钮**
  - 在顶部导航栏（`app-layout.tsx`）和登录/注册卡片（`auth-layout.tsx`）语言切换按钮左侧新增 GitHub 图标按钮。
  - 构建时按优先级动态解析仓库地址：`VITE_GITHUB_REPO_URL` / `GITHUB_REPO_URL` → `GITHUB_SERVER_URL` + `GITHUB_REPOSITORY` → `git remote get-url origin`（不写死仓库，未获取到时自动隐藏），并在 `Dockerfile.standalone` 中透传可选构建 `ARG`。
- **远程升级状态自动收敛与目标版本号显示**
  - 后端新增进行中无进度更新 `10m` 自动转为超时失败（`failed`）、终态保留 `30m` 后自动清理，以及实时版本达标时自动清除旧的未成功状态。
  - 节点列表与升级弹窗的状态徽章统一附带目标版本号（如 `已下发 v0.2.2`、`下载中 v0.2.3 45%`、`升级失败 v0.2.2`）。
  - 存在旧目标的 `已下发` 或 `升级失败/超时` 状态时，继续保留可点击的 `可升级 vX.Y.Z` 入口。
- **单服务流量统计接入面板**
  - 服务列表（`/services`）新增「流量」列，展示 `今日` / `7天` 紧凑读数，悬停 Tooltip 显示入站 / 出站明细；同网关多行共享查询缓存（`pageSize: 1000`、`staleTime: 30s`、`refetchInterval: 60s`）。
  - 服务详情概览页（`/services/detail`）新增「流量统计」卡片，支持 `近 7 天 / 近 30 天` 切换、汇总指标（总流量 / 入站 / 出站 / 今日）与每日堆叠柱状图（悬停/点击查看每日读数）。
  - 支持 `${user}.${name}` 代理名匹配与本地日期窗口（`endDay` 取次日，避免时区差异截断当天样本）；外部网关友好提示暂不支持。
  - 补齐 `zh-CN` / `zh-TW` / `en` / `fr` 四语言词条。
- **运行状态上报稳定性修复（减少「未知 / 上次运行」误报）**
  - Agent 上报周期由 `30s` 缩短为 `15s`；Master 侧 `FRPClientRuntimeStaleAfter`、`FRPServerRuntimeStaleAfter`、`WorkerRuntimeStaleAfter` 由 `90s` 放宽至 `3m`（节点真正离线仍由连接状态与 `SessionID` 即时判定，且兼容旧版 `v0.2.0–v0.2.3` 节点）。
  - 单次运行状态与流量上报 RPC 超时由 `5s` 放宽至 `15s`。
  - 上报失败时 `5s` 后自动重试；检测到代理处于 `""` / `"new"` / `"wait start"` 且无错误时，`3s` 后自动补报一次（去重且随 `ctx` 取消）。
- **批量远程升级体验与下载可靠性**
  - 升级弹窗新增「一键选择需升级节点（`>v0.2.0` 且 `<目标版本`）」与「清空已选」按钮；节点下拉选择器显示当前版本。
  - 多选节点改为紧凑短胶囊（Pill）展示（带状态点、版本、运行环境/阶段徽章与移除按钮），仅在下载中/失败/探测异常时展开详情卡片。
  - 新增默认勾选的「跳过已是目标版本的节点」选项，避免重复推送同版本。
  - 强化 `Alert` 组件的 `warning` / `info` / `success` / `destructive` 视觉提示。
  - 移除 `utils/files.go` 中 `req/v3` 默认的 `2m` 隐藏总下载超时，改为响应头超时 `60s` + 空闲卡死检测 `90s` 并支持重试。
- **Windows `upgrade.lock` 残留修复**
  - 改用内核托管的 `windows.LockFileEx`（配合 `sync.Once` 释放），避免进程异常退出后残留锁文件导致后续升级被阻塞。
- **测试补全**
  - 恢复并保留 `services/workerd/workers_manager_test.go` 原有用例，将下载 URL 单测拆分为 `workers_manager_download_test.go`。
  - 补充 `rpc_report_runtime_test.go`、`service-traffic.test.ts`、`repo-url.test.ts`、`download_progress_test.go`、`lock_test.go` 等单元测试，并扩展 `tracker_test.go` 与 `version.test.ts`。

### `v0.2.3`（`41d1b4c` .. `8b50e41`）

- **容器运行环境检测与升级前防护**
  - 新增 `POST /api/v2/agent/runtime-env` 上报节点运行环境（容器 / 宿主机、服务管理器可用性）。
  - 升级弹窗自动识别容器部署节点并显示醒目提醒，默认取消勾选「替换成功后重启服务」，避免误触发服务管理器报错。
- **GitHub Releases 版本选择器与版本提醒**
  - 新增 `GET /api/v2/agent/releases` 接口（含缓存、Atom/代理回退与 SemVer 排序），远程升级支持直接选择历史或最新稳定版本。
  - 节点列表、详情页与概览摘要增加与最新版本的差异提醒和快捷升级入口。
- **`workerd` 安装弹窗与加速代理**
  - 新增 `workerd` 安装弹窗，支持选择 GitHub 下载加速与自定义下载地址。
  - 修复自定义 `workerd` 下载地址被忽略或被二次拼接代理前缀的问题。
- **前端代码规范修复**
  - 修复远程升级进度 UI 的 ESLint 错误。

### `v0.2.2`（`517e556`）

- **远程升级实时进度上报**
  - 打通 `Agent → Master → WebUI` 实时升级状态与进度回报（已下发、下载中含字节数/百分比、替换/重启中、成功、失败与错误详情）。
- **界面与交互打磨**
  - 优化远程升级、节点连接/加入弹窗与设置页面的布局与提示文案，完善四语言校验脚本。

### `v0.2.1`（`f08ca9d` .. `9333bcf`）

- **节点重命名**
  - 后端新增节点更新接口与 DAO/单测，前端节点详情与设置页支持修改节点名称。
- **僵尸 RPC 连接自动复位**
  - 自动检测并重置 Master/Agent 之间失效的僵尸 RPC 连接，解决服务正常连通却长期误显离线的问题。
- **本分支下载源、镜像与命令预设**
  - 默认下载源切换为 `moyefu/frp-panel` Releases，Docker 镜像切换为 `ghcr.io/moyefu/frp-panel`。
  - 节点连接、加入、升级与平台设置页提供可选 GitHub 下载加速预设（默认 `https://githubdown.moyefu.cn/`，可选其他常用镜像或直连）。
  - 生成的安装/启动命令默认使用双引号，提升 Windows / Shell 通用性。
- **精简版 Agent 构建与 CI 调整**
  - 构建脚本在全量版 `frp-panel` 之外同时产出精简版 `frp-panel-agent`（原 `client` 重命名并优化体积）。
  - 关闭推送到 `main` 时自动部署 GitHub Pages 文档站。

### `v0.2.0`（`ee5b367` .. `cf5d3da`）

- **同步上游 v2 架构**
  - 合并 [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel) v2（`0faaaca`），原 v1 分支备份于 `v1-backup`。
- **跨平台安全 `restart` 命令**
  - 新增 Windows / Unix 跨平台分离式安全重启逻辑，避免通过 `frp-panel` 自身隧道 SSH 执行 `restart` 时中断导致只停不启。
- **FRPC 隧道自愈看门狗（`frpc_watchdog`）**
  - 周期检测卡死/掉线的代理隧道并按退避策略自动重建，避免人工介入才能恢复。
- **Tag 自动构建 Docker 镜像**
  - 更新 GitHub Actions 工作流，在推送 `v*` tag 时自动构建并推送 Docker 镜像至 GHCR。
- **OpenAPI 接口文档**
  - 在根目录新增完整 OpenAPI 3.0.3 规范文件 [`openapi.yaml`](./openapi.yaml)（含备注与示例，可直接导入 Apifox）。
- **文件句柄修复**
  - 修复 `utils.WriteFile` 未关闭文件句柄的问题。

### `v0.1.38`（`089b5d5` .. `caa824a`，v1）

- **Windows `workerd` 支持**：补齐 Windows 平台 `workerd` 执行管理器与下载/配置适配。
- **CI 与发布文档**：修复 `master.workflow.yml` 权限与 Docker Hub 条件判断，新增 [`git-README.md`](./git-README.md) 构建发布说明。

---

## 快速开始（Docker Compose）

v2 默认端口为 HTTP/WebUI **`9881`**、gRPC **`9882`**，且已从 v1 的 `CLIENT_*` 环境变量改为 `AGENT_*`。

```yaml
services:
  frpp-master:
    image: ghcr.io/moyefu/frp-panel:latest
    network_mode: host
    environment:
      APP_ENABLE_REGISTER: false
      APP_GLOBAL_SECRET: replace_with_your_random_secret # 迁移旧库时请与原值保持一致
      MASTER_RPC_HOST: ${HOSTNAME}
      MASTER_RPC_PORT: ${RPC_PORT:-9882}
      MASTER_API_HOST: ${HOSTNAME}
      MASTER_API_PORT: ${WEB_PORT:-9881}
      MASTER_API_SCHEME: https
      AGENT_RPC_URL: wss://${HOSTNAME}/api/v2/wsgrpc
      AGENT_API_URL: https://${HOSTNAME}
    volumes:
      - ./data:/data # 默认数据库路径：/data/frpp-v02/master.db
    restart: unless-stopped
    command: master
```

> Agent 接入、反向代理、WireGuard 组网、Worker 部署及 v1 → v2 数据迁移请参考[上游 v2 文档](https://vaala.cat/frp-panel/v2/getting-started/quickstart)。

## 致谢

本项目基于开源项目 [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel) 构建，感谢原作者与社区贡献者。
