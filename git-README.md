# FRP-Panel 构建与发布指南

本项目已对 Windows 环境下的 `workerd` 服务支持进行了兼容适配，并配置了完善的 GitHub Actions 跨平台持续集成与自动发布流水线。

---

## 一、GitHub Actions 自动构建与发布机制

仓库已合并为统一的 Tag 发布工作流 `.github/workflows/tag.workflow.yml`（**日常直接推送 `main` 分支不会触发自动构建**）。

### 1. 正式版本发布
当推送标准 SemVer 正式版本 Tag（如 `v0.2.5`）时，一次运行完成全部构建与发布：
- **Release**：通过 `softprops/action-gh-release` 仅发布精确版本 `v0.2.5`（标记为 GitHub 原生 `Latest`，自动生成 Release Notes，不再额外维护名为 `latest` 的 Git Tag）。
- **Docker 镜像（GHCR，若配置密钥则同步 Docker Hub）**：
  - 标准镜像：`:v0.2.5`、`:v0.2`、`:latest`
  - `workerd` 镜像：`:v0.2.5-workerd`、`:v0.2-workerd`、`:latest-workerd`

```bash
git tag v0.2.5
git push origin v0.2.5
```

---

### 2. 预览版（Pre-release，建议带递增序号）发布
当推送带预发布标识的 SemVer Tag（建议带序号，如 `v0.2.5-alpha.1` → `v0.2.5-alpha.2` → `v0.2.5-rc.1`）时，仅发布预览版，**不会覆盖 `latest` 正式版**：
- **Release**：仅创建/更新精确版本 Pre-release（如 `v0.2.5-alpha.1`，`prerelease: true`、`make_latest: false`，自动生成 Release Notes）。
- **Docker 镜像**（通道标签取预发布前缀，如 `alpha` / `beta` / `rc`）：
  - 标准镜像：`:v0.2.5-alpha.1`、`:alpha`
  - `workerd` 镜像：`:v0.2.5-alpha.1-workerd`、`:alpha-workerd`

```bash
git tag v0.2.5-alpha.1
git push origin v0.2.5-alpha.1
```

---

### 3. GitHub 网页手动一键构建（Workflow Dispatch）
若需要临时重新构建，无需提交新代码或打 Tag：
1. 打开 GitHub 仓库页面，点击顶部的 **Actions** 标签。
2. 在左侧选择 **Release**。
3. 点击右侧的 **Run workflow**，按需填写 `release_tag` 并选择是否勾选 `prerelease`（默认勾选，发布到 `alpha` 通道）。

---

## 二、支持的平台与二进制文件清单

每次发布会自动编译以下 18 个独立的平台二进制包（包含服务端与客户端）：

| 操作系统 | 架构 | 文件名 | 说明 |
| :--- | :--- | :--- | :--- |
| **Windows** | x86_64 / amd64 | `frp-panel-windows-amd64.exe`<br>`frp-panel-client-windows-amd64.exe` | **支持 Windows 原生 workerd** |
| **Windows** | arm64 | `frp-panel-windows-arm64.exe`<br>`frp-panel-client-windows-arm64.exe` | Windows ARM 设备使用 |
| **Linux** | x86_64 / amd64 | `frp-panel-linux-amd64`<br>`frp-panel-client-linux-amd64` | 常用 Linux 服务器 |
| **Linux** | aarch64 / arm64 | `frp-panel-linux-arm64`<br>`frp-panel-client-linux-arm64` | 树莓派 4/5、ARM 云服务器 |
| **Linux** | ARMv7 / ARMv6 | `frp-panel-linux-armv7l` / `armv6l`<br>`frp-panel-client-linux-armv7l` / `armv6l` | 嵌入式与老旧 ARM 设备 |
| **Linux** | RISC-V 64 | `frp-panel-linux-riscv64`<br>`frp-panel-client-linux-riscv64` | RISC-V 架构设备 |
| **macOS** | Intel (amd64) | `frp-panel-darwin-amd64`<br>`frp-panel-client-darwin-amd64` | Intel Mac |
| **macOS** | Apple Silicon | `frp-panel-darwin-arm64`<br>`frp-panel-client-darwin-arm64` | M1/M2/M3/M4 系列 Mac |

- `frp-panel-*`：完整版，包含服务端功能以及内嵌的 Web 管理面板。
- `frp-panel-client-*`：纯客户端，用于节点接入。

---

## 三、本地编译指南

仅在本地修改代码需要**立即在当前机器进行调试与功能验证**时，才建议在本地执行构建。

### 1. 前端构建（主程序 Web 控制台）
主程序 `cmd/frpp` 内嵌了 `cmd/frpp/out` 静态资源。若修改了前端页面，需重新构建：
```bash
cd www
pnpm install
pnpm build
cd ..
```
*构建完成后会自动将导出文件同步至 `cmd/frpp/out` 目录。*

### 2. 本地快速编译可执行文件
在项目根目录下执行：

- **Windows 本地构建**：
  ```powershell
  # 编译完整主端 (带控制台)
  go build -o frp-panel.exe ./cmd/frpp

  # 编译纯客户端
  go build -o frp-panel-client.exe ./cmd/frppc
  ```

- **Linux / macOS 本地构建**：
  ```bash
  # 编译完整主端
  go build -o frp-panel ./cmd/frpp

  # 编译纯客户端
  go build -o frp-panel-client ./cmd/frppc
  ```

---

## 四、Windows 平台 Workerd 运行说明

本分支已补齐 Windows 平台对 Cloudflare `workerd` 的兼容支持：
1. **自动路径检索**：优先从系统 PATH、当前目录、执行文件所在目录以及标准安装目录（如 `D:\Program Files\frpp\workerd.exe`）查找 `workerd.exe`。
2. **端口与网络兼容**：由于 Windows 原生不支持 Linux 的 `unix-abstract` 套接字，本分支已实现自动映射为本地回环 TCP 端口（12000-32000 范围哈希映射），无缝对接 FRP 隧道代理。
3. **进程生命周期与资源清理**：实现了 Windows 下的平滑停止信号与进程句柄释放重试，避免文件占用冲突（Sharing Violation）。

**客户端运行示例**：
```powershell
.\frp-panel-client-windows-amd64.exe client `
  -s <CLIENT_SECRET> `
  -i <CLIENT_ID> `
  --api-url https://<PANEL_HOST>:443 `
  --rpc-url wss://<PANEL_HOST>:443
```
