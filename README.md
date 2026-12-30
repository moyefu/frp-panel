# FRP-Panel (moyefu Fork)

This repository is a fork of [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel) (merged with upstream v2 up to `0faaaca`) for managing frp NAT traversal, WireGuard mesh networking, and edge JavaScript Worker functions from a single web console.

- **Upstream Repository**: [VaalaCat/frp-panel](https://github.com/VaalaCat/frp-panel)
- **Upstream Documentation**: [English Docs](https://vaala.cat/frp-panel/en/) · [Quickstart](https://vaala.cat/frp-panel/en/v2/getting-started/quickstart) · [v1 → v2 Migration Guide](https://vaala.cat/frp-panel/en/v2/getting-started/migration) · [中文文档](https://vaala.cat/frp-panel/)
- **Docker Image (this fork)**: `ghcr.io/moyefu/frp-panel`
- **Releases (this fork)**: [GitHub Releases](https://github.com/moyefu/frp-panel/releases) (provides both full `frp-panel` and slim `frp-panel-agent` binaries)
- **Additional Docs**: [OpenAPI 3.0.3 Spec (importable into Apifox)](./openapi.yaml) · [Build & Release Guide](./git-README.md)
- **Legacy Backup**: v1 branch is preserved on `v1-backup` (`ee5b367`)

English | [中文](./README_zh.md)

---

## Changes Over Upstream (by Tag)

The sections below list only what was added or changed on top of [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel), ordered from newest to oldest.

### `v0.2.7`

- **Master `/mcp` Server & unified token management**
  - Added Master-only Streamable HTTP `/mcp` server exposing platform operations plus node log retrieval and interactive terminal control for AI-assisted debugging.
  - Refactored Settings → API Tokens into unified **Tokens** covering **API Tokens**, **Join Tokens**, and **MCP Tokens**, with `openapi.yaml`-aligned scoped permissions (including an "All" shortcut), notes, expiration, edit, revoke/restore, and delete.
- **Router-friendly `agent-lite` build & Linux MIPS support**
  - Slimmed agent dependencies (`net/http` replacing `imroc/req`, decoupled `casbin`/`gin`/`k8s.io`), added Linux `mips`/`mipsle`/`mips64`/`mips64le` support, and introduced UPX-compressed `agent-lite` builds without `gvisor`/`frps`/`workerd` (`linux/mips`: **5.91 MB**, `arm64`: **6.10 MB**, `amd64`: **7.54 MB**).
  - Updated `agent-install.sh` (`--binary-type agent-lite`, auto-defaulting MIPS to `agent-lite`), upgrade flavor matching, and WebUI join/upgrade dialogs; hardened `build.sh` package paths and UPX fallback.
- **Direct-process upgrades & OpenWrt/iStoreOS compatibility**
  - Added per-node upgrade prompt muting, direct-process self-restart remote upgrades (for background agents without a system service), and NFS target path guards.
  - Improved iStoreOS/OpenWrt `procd` boot/pidfile detection, detached upgrade worker handling, `nftables` WireGuard firewall fallback, and rootless-`sudo` installation.
- **WireGuard advertised routes & routing cache fixes**
  - Added cross-platform OS routing table synchronization (`netlink` on Linux, `netsh` on Windows) for peers' advertised subnets in both `embedded` and `kernel` backends, automatically skipping host-connected LAN subnets and peer endpoint IPs to prevent routing loops; added intra-interface relay `FORWARD` rules (`-i iface -o iface`).
  - Fixed `RouteStateCache` `hashPlanInputs` omitting `AdvertisedRoutes` and Phase-2 peer fields so advertised-route updates immediately break cooldown and propagate to peers.
- **Migration stability & debug console UX**
  - Auto-repaired migrated FRP client proxy rows containing both `raw_config` and `typed_config` (`proxy source cannot have a second typed config`) and reclaimed empty service connectors when deleting Workers.
  - Fixed debug terminal bottom-line clipping caused by `@xterm/addon-fit` border-box padding and added one line of bottom breathing room in both terminal and log panes.

### `v0.2.6`

- **Master self-upgrade & binary flavor management**
  - Added Master self-upgrade UI and API under **Settings → System** (`/settings/system`), with version selection, mirror presets, and restart control.
  - Added `full` vs `agent` binary flavor detection, matching, and switching during remote upgrades, automatic HTTP/1.1 retry fallback for downloads, and removed the dead `ghfast.top` mirror preset.
- **Binary & frontend size reduction**
  - Split Agent CLI/runtime into `cmd/frpp/agentcmd` and decoupled `services/dao` from `services/rpc` via `rpc.UpdateAgentLastSeenAtHook`, removing Master, DB/SQLite/Postgres/SQLServer, Casbin, GeoIP, and embedded scripts from `frp-panel-agent-*` (`linux/amd64`: **51.46 MB → 37.97 MB**, **-26.2%**).
  - Added build-time gzip pre-compression for `www/out` (`15.98 MB → 4.31 MB`) with direct `Content-Encoding: gzip` serving and transparent gunzip fallback (`frp-panel-linux-amd64`: **67.56 MB → 55.89 MB**, **-17.3%**); removed unused legacy `cmd/frpp/out/`.
- **Script-based deployment, Docker join & arch guards**
  - Added Master-hosted `/scripts/:name` and GitHub Release installer scripts (`frp-panel-agent-install.{sh,ps1,bat}`) for one-line OS/arch-aware download, run, and service installation.
  - Replaced `Kubernetes` with `Docker` (`docker run` command + downloadable `docker-compose.yml`) in the agent join dialog.
  - Added OS/arch binary verification (`VerifyBinary`, macOS Fat Mach-O, `workerd` staging check) and shell platform guards in generated install commands.
- **CLI & Linux service manager improvements**
  - Updated `upgrade` to auto-detect installed system service(s) (auto-selects a single service, replaces binary only if none found, prompts only when both master and agent services exist).
  - Added root `-v` / `--version` flag without conflicting with `upgrade -v <version>`.
  - Expanded Linux service manager detection beyond `systemd`/`openrc` to `procd` (OpenWrt/iStoreOS), `sysvinit`, `upstart`, `runit`, and `s6`, with container false-positive guards and `$PATH` fallbacks.
- **Component install progress & WebUI/Debug UX**
  - Added real-time `workerd` / `WireGuard` installation progress reporting (`POST /api/v2/agent/install/report`), hiding `0%` and showing a sliding indeterminate bar before exact progress is known.
  - Compacted agent list OS metadata into a two-line icon with hover tooltip.
  - Fixed light-mode terminal ANSI contrast (`minimumContrastRatio: 4.5`), added an independent terminal theme switcher (`auto`/`dark`/`light`/`one-dark`/`dracula`/`powershell`), fixed Base UI `DropdownMenuGroup` crash, returned console focus in a single click when closing the theme menu, and sorted `AgentCombobox` online-first with leading status badges.

### `v0.2.5`

- **OS & distribution version badges**
  - Extended `RuntimeEnv` to report OS name, version, and pretty label (e.g. `Windows 10 22H2`, `Windows 11 24H2`, `Ubuntu 24.04`, `Kali`, `CentOS`, `macOS`), with Windows 11 promotion for build ≥ 22000.
  - Displayed OS badges across the agents list, detail header, and environment summary card.
- **Windows WireGuard remote installer & kernel tunnel reliability**
  - Fixed a Windows kernel WireGuard startup race where the temporary `<name>.conf` was deleted before the asynchronous tunnel service finished loading it; extended `wgctrl` configure retry window.
  - Added remote silent installation for official WireGuard for Windows MSI (`POST /api/v2/agent/install_wireguard` over `Event_EVENT_DATA`), normalizing Windows backslashes for `msiexec.exe`, decoding UTF-16LE errors safely for protobuf, and stopping portal form-submit event bubbling.
  - Changed `HasWireGuard` to `*bool` for proper 3-state JSON reporting (`true` / `false` / omitted for legacy agents).
  - Enforced Windows WireGuard form guards: auto-switches to `kernel`, disables `embedded`, and validates ASCII tunnel names (`1–32` chars).
- **Windows & macOS `workerd` remote installation & runtime prompts**
  - Added default Cloudflare `v1.20250505.0` release URLs for `windows/amd64`, `darwin/amd64`, and `darwin/arm64`; removed the Linux-only restriction and extracted `workerd.exe` into the agent executable directory on Windows (avoiding `C:\Windows\System32` under Windows Service).
  - Updated `workerd` install dialog to detect both OS and architecture, preventing Windows nodes from previewing/submitting Linux binaries.
  - Added 3-state `has_workerd` / `workerd_path` detection, immediate Master cache updates, missing-`workerd` warning buttons and one-click install on `/workers` and `/workers/detail`, and environment capability status/install controls on `/agents/detail`.
  - Fixed `exec_manager_windows.go` leaking `uid` entries when `workerd.exe` is missing, added `binaryMu` locking and wake signaling so waiting Workers start immediately once `workerd` is installed, and tightened `completeWorkerdBinaryPath` to exact `workerd.exe` / `workerd` matching.
- **Upgrade dialog prerelease filtering & unified Release workflow**
  - Default-hid prerelease versions in the upgrade dialog behind a **Show prereleases** checkbox; grouped dropdown entries into `Stable` / `Prereleases (latest 5)` / `Custom version`, filtered out superseded prereleases, and aligned both frontend and backend SemVer 2.0.0 numeric prerelease ordering (`alpha.10 > alpha.2`).
  - Unified stable and prerelease builds into a single tag-triggered `Release` workflow using SemVer prerelease tags (`vX.Y.Z-alpha.N`), rolling Docker `:alpha` channel tags, and skipping the rolling `alpha` GitHub Release for prereleases.
  - Fixed false-positive container detection on Linux hosts running Docker/containerd by checking only container-relevant mount points (`/`, `/etc/hosts`, `/etc/resolv.conf`, `/etc/hostname`).

### `v0.2.4`

- **Dynamic GitHub repository button in the header**
  - Added a GitHub icon button next to the language switcher in the top-right header (`app-layout.tsx`) and login/register card (`auth-layout.tsx`).
  - Resolves the repository URL dynamically at build time from `VITE_GITHUB_REPO_URL` / `GITHUB_REPO_URL`, `GITHUB_SERVER_URL` + `GITHUB_REPOSITORY`, or `git remote get-url origin` (never hardcoded; hidden if unavailable), with optional `ARG` pass-through in `Dockerfile.standalone`.
- **Upgrade progress lifecycle & target version labels**
  - Added automatic timeout (`10m` without progress updates → `failed`), terminal retention cleanup (`30m`), and live version convergence (clears stale non-succeeded status once a node reaches/exceeds the target version).
  - Appended target versions to upgrade phase badges (e.g. `Dispatched v0.2.2`, `Downloading v0.2.3 45%`, `Failed v0.2.2`) across the agent list and upgrade dialog.
  - Kept the clickable update reminder (`Upgrade vX.Y.Z`) visible when an active dispatch targets an older release or an upgrade failed/timed out.
- **Per-service traffic statistics in the WebUI**
  - Added a **Traffic** column to the Services list (`/services`) showing compact `Today` / `7d` totals with an inbound/outbound tooltip; rows on the same gateway share a cached query (`pageSize: 1000`, `staleTime: 30s`, `refetchInterval: 60s`).
  - Added a **Traffic** card to the Service detail overview (`/services/detail`) with `7 days` / `30 days` toggles, summary metrics (total, inbound, outbound, today), and a daily stacked bar chart with hover/click readouts.
  - Matched `${user}.${name}` proxy names and used a timezone-safe local date window (`endDay` set to tomorrow so today's samples are not clipped); shows a clear unsupported notice for external gateways.
  - Added translations across `zh-CN`, `zh-TW`, `en`, and `fr`.
- **Runtime status reporting reliability (reduces false "Unknown / Previously running" flips)**
  - Reduced Agent report interval from `30s` to `15s`; widened Master `FRPClientRuntimeStaleAfter`, `FRPServerRuntimeStaleAfter`, and `WorkerRuntimeStaleAfter` from `90s` to `3m` (real node disconnects are still detected immediately via connection state and `SessionID`, while also smoothing `v0.2.0–v0.2.3` agents).
  - Increased runtime and traffic report RPC timeout from `5s` to `15s`.
  - Scheduled a `5s` retry after transient report failures and a `3s` follow-up report when proxies are still starting (`""`, `"new"`, or `"wait start"` with no error), deduplicated and cancel-safe on `ctx`.
- **Batch remote upgrade UX & download reliability**
  - Added **Select upgradable nodes (`>v0.2.0` and `<target`)** and **Clear selection** controls in the upgrade dialog; displayed current versions in the node selector.
  - Replaced tall vertical selected-node lists with compact wrapping pills (status dot, version, runtime/phase badges, remove button); expanded detail cards only for downloading, failed, or probe-error states.
  - Added a default-checked **Skip nodes already on target version** option to avoid redundant pushes.
  - Strengthened `Alert` visual prominence for `warning`, `info`, `success`, and `destructive` variants.
  - Removed the hidden `2m` default total download timeout from `req/v3` in `utils/files.go`, replacing it with a `60s` response-header timeout and `90s` idle stall detection with retries.
- **Windows `upgrade.lock` fix**
  - Replaced file-based locking with kernel-managed `windows.LockFileEx` (with `sync.Once` unlock) so crashed upgrades never leave stale locks behind.
- **Tests**
  - Restored existing tests in `services/workerd/workers_manager_test.go` alongside `workers_manager_download_test.go`.
  - Added unit tests in `rpc_report_runtime_test.go`, `service-traffic.test.ts`, `repo-url.test.ts`, `download_progress_test.go`, and `lock_test.go`, and expanded `tracker_test.go` and `version.test.ts`.

### `v0.2.3` (`41d1b4c` .. `8b50e41`)

- **Container runtime detection & pre-download guard**
  - Added `POST /api/v2/agent/runtime-env` to report whether an Agent runs in a container and whether a system service manager is available.
  - Upgrade dialog detects containerized nodes, displays a warning banner, and automatically unchecks "Restart service after replacement" to avoid failing service-manager calls.
- **GitHub Releases version picker & update reminders**
  - Added `GET /api/v2/agent/releases` (cached, Atom/proxy fallback, SemVer sorting) so remote upgrades can target the latest stable or historical releases.
  - Added version mismatch reminders and quick-upgrade triggers in the agent list, detail page, and summary card.
- **`workerd` install dialog & mirror selector**
  - Added a `workerd` install dialog with selectable GitHub mirror presets and custom download URL input.
  - Fixed custom `workerd` download URLs being ignored or double-prefixed with a mirror proxy.
- **Frontend lint fix**
  - Resolved ESLint errors in the agent upgrade progress UI.

### `v0.2.2` (`517e556`)

- **Real-time remote upgrade progress reporting**
  - Wired end-to-end `Agent → Master → WebUI` progress updates (dispatched, downloading with bytes/percent, replacing/restarting, succeeded, failed with error details).
- **UI polish**
  - Refined upgrade, agent connection/join, and settings dialogs and tightened the 4-locale i18n check script.

### `v0.2.1` (`f08ca9d` .. `9333bcf`)

- **Agent rename**
  - Added backend update endpoint/DAO/tests and UI support to rename existing nodes from agent detail settings.
- **Automatic reset of zombie RPC connections**
  - Detects and resets stale Master/Agent RPC sessions to fix nodes staying falsely offline while tunnels remain reachable.
- **Fork download defaults, Docker image & command presets**
  - Switched default downloads to `moyefu/frp-panel` Releases and Docker image to `ghcr.io/moyefu/frp-panel`.
  - Added selectable GitHub mirror presets (defaulting to `https://githubdown.moyefu.cn/`, plus common mirrors and direct download) across connection, join, upgrade, and platform settings dialogs.
  - Changed generated CLI commands to use double quotes for better Windows/Shell compatibility.
- **Slim Agent builds & CI update**
  - Updated `build.sh` to produce both full `frp-panel` and slim `frp-panel-agent` binaries.
  - Disabled automatic GitHub Pages docs deployment on push to `main`.

### `v0.2.0` (`ee5b367` .. `cf5d3da`)

- **Upstream v2 merge**
  - Merged [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel) v2 (`0faaaca`); preserved v1 on branch `v1-backup`.
- **Safe cross-platform `restart` command**
  - Added detached restart handling for Windows and Unix so running `restart` over an SSH tunnel served by `frp-panel` does not strand the service stopped.
- **FRPC tunnel self-healing watchdog (`frpc_watchdog`)**
  - Monitors stuck/dropped proxies and automatically rebuilds the client with backoff instead of requiring manual intervention.
- **Automated Docker builds on tags**
  - Updated GitHub Actions workflows to build and push Docker images to GHCR when pushing `v*` tags.
- **OpenAPI 3.0.3 spec**
  - Added [`openapi.yaml`](./openapi.yaml) at the repository root with complete notes and examples ready for Apifox import.
- **File handle leak fix**
  - Closed the file handle in `utils.WriteFile`.

### `v0.1.38` (`089b5d5` .. `caa824a`, v1)

- **Windows `workerd` support**: Added Windows execution manager, download handling, and config adaptations for `workerd`.
- **CI & release docs**: Fixed `master.workflow.yml` permissions/Docker Hub conditions and added [`git-README.md`](./git-README.md).

---

## Quickstart (Docker Compose)

v2 defaults to **`9881`** (HTTP/WebUI) and **`9882`** (gRPC), and renames v1 `CLIENT_*` environment variables to `AGENT_*`.

```yaml
services:
  frpp-master:
    image: ghcr.io/moyefu/frp-panel:latest
    network_mode: host
    environment:
      APP_ENABLE_REGISTER: false
      APP_GLOBAL_SECRET: replace_with_your_random_secret # Keep the same value when migrating an existing DB
      MASTER_RPC_HOST: ${HOSTNAME}
      MASTER_RPC_PORT: ${RPC_PORT:-9882}
      MASTER_API_HOST: ${HOSTNAME}
      MASTER_API_PORT: ${WEB_PORT:-9881}
      MASTER_API_SCHEME: https
      AGENT_RPC_URL: wss://${HOSTNAME}/api/v2/wsgrpc
      AGENT_API_URL: https://${HOSTNAME}
    volumes:
      - ./data:/data # Default DB path: /data/frpp-v02/master.db
    restart: unless-stopped
    command: master
```

> For Agent enrollment, reverse proxy setup, WireGuard mesh networking, Workers, and v1 → v2 database migration, see the [upstream v2 documentation](https://vaala.cat/frp-panel/en/v2/getting-started/quickstart).

## Acknowledgements

Built on top of [`VaalaCat/frp-panel`](https://github.com/VaalaCat/frp-panel). Thanks to the original author and contributors.
