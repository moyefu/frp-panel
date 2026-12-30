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

### `v0.2.7`

- **Master `/mcp` 服务与统一令牌管理**
  - 新增仅 Master 可用的 Streamable HTTP `/mcp` 接口，支持全平台管理及节点日志获取、交互式终端控制，便于 AI 远程排查节点问题。
  - 将「设置 → API 令牌」升级为统一的「令牌」管理，分为 **API 令牌**、**加入令牌**、**MCP 令牌**，权限体系与 `openapi.yaml` 对齐（提供「全部」快捷选项），支持编辑权限/备注/到期时间、撤销、恢复与删除。
- **路由器精简版 `agent-lite` 与 Linux MIPS 支持**
  - 瘦身 Agent 依赖（用标准库 `net/http` 替换 `imroc/req`，解耦 `casbin`/`gin`/`k8s.io`），新增 Linux `mips`/`mipsle`/`mips64`/`mips64le` 构建与 UPX 压缩的 `agent-lite` 版本（裁剪 `gvisor`/`frps`/`workerd`，`linux/mips` 仅 **5.91 MB**、`arm64` **6.10 MB**、`amd64` **7.54 MB**）。
  - 更新安装脚本（`--binary-type agent-lite`，MIPS 默认选用 `agent-lite`）、升级类型自动匹配与前端加入/升级界面，并加固 `build.sh` 编译路径与 UPX 压缩降级策略。
- **直接进程远程升级与 OpenWrt / iStoreOS 兼容增强**
  - 支持按节点屏蔽本次升级提示、无系统服务/配置文件的直接后台进程自重启升级，以及 NFS 挂载目录替换防冲突保护。
  - 增强 iStoreOS/OpenWrt 的 `procd` 启动与 pidfile 检测、独立升级守护进程、`nftables` WireGuard 防火墙回退以及非 root `sudo` 安装。
- **WireGuard 公布路由系统路由同步与缓存修复**
  - 为 Linux（`netlink`）与 Windows（`netsh`）托管节点的 `embedded` / `kernel` 后端补齐公布子网系统路由表自动同步与清理，自动跳过本机直连网段和 Peer 接入地址以防环路；中转节点防火墙同步补齐同接口转发放行（`-i iface -o iface`）。
  - 修复 `RouteStateCache` 中 `hashPlanInputs` 遗漏 `AdvertisedRoutes` 等字段导致单独修改公布路由时命中冷却缓存不立即下发的问题。
- **数据迁移修复与调试控制台体验优化**
  - 自动修复迁移数据中 `raw_config` 与 `typed_config` 同时存在导致的 `proxy source cannot have a second typed config` 报错，并在删除 Worker 时自动回收空服务连接器。
  - 修复调试终端因 `@xterm/addon-fit` 内边距计算导致的底部裁切问题，并为终端与日志视图底部增加一行留白。

### `v0.2.6`

- **Master 自升级与程序包类型管理**
  - 在「设置 → 系统」（`/settings/system`）新增 Master 自身在线升级功能，支持选择版本、加速源与重启控制。
  - 识别节点 `full` / `agent` 程序包类型，远程升级自动匹配并支持切换；下载链路增加 HTTP/1.1 降级重试，并移除失效加速地址 `ghfast.top`。
- **二进制与前端产物精简**
  - 将 Agent CLI/运行入口拆分为独立包 `cmd/frpp/agentcmd`，并通过 `rpc.UpdateAgentLastSeenAtHook` 解耦 `services/dao`，彻底剥离 `frp-panel-agent-*` 中的 Master、SQLite/DB、GeoIP 与嵌入脚本依赖（`linux/amd64`：**51.46 MB → 37.97 MB**，**-26.2%**）。
  - 构建阶段将 `www/out` 预压缩为 `.gz`（`15.98 MB → 4.31 MB`），服务端优先直出 `Content-Encoding: gzip` 并兼容不支持 gzip 客户端的透明解压（全量版 `frp-panel-linux-amd64`：**67.56 MB → 55.89 MB**，**-17.3%**）；同时清理遗留 `cmd/frpp/out/` 目录。
- **脚本化一键部署、Docker 接入与架构防呆**
  - Master 内置 `/scripts/:name` 并随 Release 发布 `frp-panel-agent-install.{sh,ps1,bat}`，支持一行命令自动识别系统/架构下载运行或安装为系统服务。
  - 加入节点弹窗将 Kubernetes 替换为 Docker，提供 `docker run` 一键命令与可下载的 `docker-compose.yml`。
  - 增加二进制 OS/架构校验（`VerifyBinary`、macOS Fat Mach-O、`workerd` 暂存校验）以及安装命令平台/架构不匹配提示。
- **CLI 与 Linux 服务管理器探测优化**
  - `upgrade` 自动探测本机已安装的系统服务（单服务自动选用，无服务仅替换并提示手动重启，双服务才要求 `--service-name`）。
  - 根命令支持 `-v` / `--version` 查看版本，且不与 `upgrade -v <版本>` 冲突。
  - 扩展 Linux 服务管理器探测，除 `systemd` / `openrc` 外新增识别 `procd`（OpenWrt/iStoreOS）、`sysvinit`、`upstart`、`runit`、`s6`，并增强容器防误判与 `$PATH` 回退。
- **组件安装进度与 WebUI/调试终端体验**
  - 新增 `workerd` / `WireGuard` 实时安装进度回传（`POST /api/v2/agent/install/report`），未拿到精确百分比时隐藏 `0%` 并展示滑动不确定态进度条。
  - 节点列表系统信息改为紧凑两行图标 + 悬停 Tooltip。
  - 修复浅色模式终端 ANSI 对比度（`minimumContrastRatio: 4.5`），新增终端独立主题切换（`auto`/`dark`/`light`/`one-dark`/`dracula`/`powershell`），修复 Base UI 菜单崩溃及切主题后点击控制台需点两次聚焦的问题；新建会话下拉框将在线节点前置并将状态徽标移至名称前。

### `v0.2.5`

- **节点操作系统与发行版版本徽章**
  - 扩展 `RuntimeEnv` 上报系统名称、版本号与友好名称（如 `Windows 10 22H2`、`Windows 11 24H2`、`Ubuntu 24.04`、`Kali`、`CentOS`、`macOS`），支持 build ≥ 22000 自动识别为 `Windows 11`。
  - 在节点列表、节点详情头部及部署环境摘要卡片中展示系统徽章。
- **Windows WireGuard 远程 MSI 安装与内核态稳定性**
  - 修复 Windows 内核态 WireGuard 启动竞态问题（`wireguard.exe /installtunnelservice` 异步读取配置前临时 `.conf` 被提前删除），并放宽 `wgctrl` 配置重试窗口。
  - 新增官方 WireGuard for Windows MSI 远程静默安装接口（`POST /api/v2/agent/install_wireguard`，基于 `Event_EVENT_DATA` JSON 信封，无需改动 protobuf），修复 `msiexec.exe` 混合斜杠路径 1619 报错、UTF-16LE 错误文本解码以及弹窗提交事件冒泡问题。
  - 将 `HasWireGuard` 改为 `*bool`，实现 `true` / `false` / 旧版未上报三态 JSON 序列化。
  - 增强 Windows 组网表单护栏：自动切换为 `内核 WireGuard`、禁用 `用户态 WireGuard`，并校验 1–32 位 ASCII 接口名。
- **Windows / macOS `workerd` 远程安装与缺失提示**
  - 补齐 Cloudflare `v1.20250505.0` 的 `windows/amd64`、`darwin/amd64`、`darwin/arm64` 默认下载地址，移除 Linux 限制；Windows 服务模式下解压 `workerd.exe` 至程序目录，避免落入 `C:\Windows\System32`。
  - 安装弹窗同时识别节点系统与架构，不再向 Windows 节点预览或提交 Linux 包。
  - 新增三态 `has_workerd` / `workerd_path` 探测与 Master 缓存即时回写；在 Worker 列表、Worker 详情及节点详情页展示安装状态与一键安装入口。
  - 修复 `exec_manager_windows.go` 在缺失 `workerd.exe` 时泄漏 `uid` 导致安装后无法启动 Worker 的问题，增加并发锁与唤醒通道（安装完成后自动拉起等待中的 Worker），并将 `completeWorkerdBinaryPath` 改为精确匹配 `workerd.exe` / `workerd`。
- **升级弹窗预发布过滤与统一 Release 工作流**
  - 升级弹窗默认隐藏预发布版本，新增「显示预发布版本」勾选框，按 `稳定版` / `预发布（最新 5 个）` / `自定义版本` 分组展示，自动过滤已被正式版覆盖的旧预发布；前后端统一支持 SemVer 2.0.0 预发布数字段比较（`alpha.10 > alpha.2`）。
  - 合并为单一 tag 触发的 `Release` 工作流，遵循 SemVer 预发布序号（`vX.Y.Z-alpha.N`），Docker 使用滚动 `:alpha` 标签，预发布不再生成滚动 `alpha` GitHub Release。
  - 修复宿主机运行 Docker/containerd 时的容器误判（仅检查 `/`、`/etc/hosts`、`/etc/resolv.conf`、`/etc/hostname` 挂载点）。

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
