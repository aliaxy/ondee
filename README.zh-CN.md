# ondee

[English](README.md) | 简体中文

面向闲置 Android 8.0+ 手机、平板与带屏音箱的超轻量原生桌面副屏。

> **ondée** *(法语)* — 一阵短促、清澈、来去很快便放晴的细雨。

把任何吃灰的安卓设备（从 4 英寸 1 GB 内存的小爱触屏音箱，到旧手机或平板）改造成 Windows 与 macOS
的桌面性能监控台和应用启动器——零 WebView，不以牺牲流畅度或电脑资源为代价。

## 为什么做 ondee？

市面上多数桌面副屏方案在安卓端运行沉重的 WebView 前端，并在桌面端塞入数十个常驻集成。在配置受限的老硬件上（例如 ARMv7
Cortex-A35 + 1 GB 内存），往往会导致 4–6 FPS 掉帧与 200 MB+ 内存占用。

`ondee` 采用完全不同的设计思路：

- **Android 端零 WebView**：使用 Kotlin + 纯 Android Framework `View`/`Canvas` 编写（`minSdk 26`，无 Jetpack
  Compose，无臃肿依赖）。
- **可扩展而不臃肿**：客户端仅内置极少数高度优化的**原生 UI 原语**（服务端驱动 UI）。未来新增天气、AI 额度、Home
  Assistant、3D 打印机等集成时，**无需更新 APK**，只需向本地 Push API 推送 JSON。
- **空闲零开销**：没有客户端连接时，Go 服务端彻底停止采集轮询（CPU `0.0%`）；切换到启动器页或熄屏时暂停性能采集；数据未变化不推送。
- **免摄像头安全配对**：自签名 ECDSA TLS + SHA-256 证书指纹固定 + 独立设备 Token，搭配 UDP 局域网自动发现与由证书指纹派生的
  6 位确认码（无需摄像头、无需扫二维码、无需 ADB）。
- **多主机自由切换**：同时配对 Windows 与 macOS；点击顶部主机名胶囊即可秒切，当前主机离线超 15 秒时自动切到另一台在线主机。

## 性能红线与实测结果

以下指标作为每个版本必须守住的硬性约束（实测环境：小米小爱触屏音箱 LX04 ARMv7 Cortex-A35 + macOS `CGO_ENABLED=0` 服务端）：

| 组件                    | 性能红线                                  | 实测结果（Release v0.1.0）                                                                         |
| :---------------------- | :---------------------------------------- | :------------------------------------------------------------------------------------------------- |
| 桌面服务端 (Go)         | `< 15 MB` RSS、活跃 `< 0.5%`、空闲 `0.0%` | 空载 `7.2 MB` / 活跃 `9.5 MB`（`phys_footprint`）、活跃 `0.1%`、空载/启动器页 `0.0%`               |
| Android 客户端 (Kotlin) | `< 30 MB` PSS、活跃 `< 3%`、待机 `< 0.5%` | `28.3–29.1 MB` PSS、活跃单核 `1.27%`（整机 `0.32%`）、待机 `0.13%`、帧时 `p50 7–11 ms / p90 13 ms` |
| Android 发布 APK        | `< 500 KB`                                | `79.9 KB`（`81,774 B`，v2 签名，零 WebView）                                                       |

## 项目结构

```text
ondee/
├── devenv.yaml / devenv.nix / devenv/   # devenv 2.x 开发环境（默认 Go；-P android 按需拉取 SDK）
├── protocol/                            # 通信协议、配对流程与原生原语规范
├── docs/                                # 产品规格、架构设计与参考设备说明（LX04）
├── server/                              # Go 服务端（Win + Mac，零构建 go:embed 网页管理页）
├── android/                             # Kotlin + Gradle 原生 Android 客户端（纯 View）
└── scripts/                             # 辅助脚本（LHM 自启、LaunchAgent、LX04 精简、Push API 示例）
```

## 安装与日常使用

1. **桌面服务端**（从 GitHub Releases 下载对应平台安装包或便携压缩包）：
   - **Windows (`amd64`)**：运行 `ondee-<version>-windows-amd64-setup.exe`（免 UAC 当前用户图形安装向导），或解压便携包 `ondee-<version>-windows-amd64.zip` 后直接双击 `ondee.exe`（无控制台黑框，驻留系统托盘；再次双击自动打开 `http://127.0.0.1:9090`）。可在控制台「设置 → 基础设置」一键开启开机自启；如需 CPU 温度监控，按需运行 `scripts/windows/install-lhm-autostart.ps1`。

   - **macOS (`arm64` / `amd64`)**：打开 `ondee-<version>-darwin-<arch>.dmg` 并将 `ondee.app` 拖入 `Applications` 即可双击运行（`LSUIElement=true` 静默驻留、零 CGO 内存稳态 `< 15 MB`；首次若触发未公证拦截，执行 `xattr -dr com.apple.quarantine /Applications/ondee.app`）。也可下载 `.tar.gz` 并配合 `LaunchAgent` 脚本管理：

     ```bash
     ./ondee-launchagent.sh install ./ondee.app
     ./ondee-launchagent.sh status
     ```

2. **Android 客户端**：在 Android 8.0+ 设备上安装 `ondee-<version>-android.apk`（后续升级可用 `adb install -r` 原地覆盖安装，保留已配对主机与 Token）。
3. **配对**：打开安卓端自动通过 UDP `9092` 发现电脑（跨网段/Tailscale 可手动输入 `<IP>:9091`），核对 6 位确认码并在电脑浏览器 `http://127.0.0.1:9090` 点击 **Approve**。

## 开发快速开始

### 使用 `devenv`（Nix / direnv）

```bash
# 默认轻量开发壳（Go、golangci-lint、treefmt、git-hooks）
devenv shell

# 开发 Android 端时按需加载 JDK、Android SDK 与 adb
devenv --profile android shell

# 构建本机与 Windows（无黑框 GUI）可执行文件
devenv tasks run server:build
devenv tasks run server:build:windows
```

### 不使用 Nix

标准工具链同样可以直接构建：

- **服务端**：在 `server/` 目录使用 Go 1.26+（`go test ./...`、`go build ./cmd/ondee`）
- **Android 端**：在 `android/` 目录使用 JDK 17 + Android SDK Platform 35 + Gradle

## 文档导航

- [docs/SPEC.md](docs/SPEC.md) — 完整 V1 产品与架构规格（含实现路线图）
- [protocol/PROTOCOL.md](protocol/PROTOCOL.md) — 通信协议、6 位码配对流程与原生 UI 原语
- [docs/LX04.md](docs/LX04.md) — 参考低端设备说明（小米小爱触屏音箱 LX04 / MT8167）
- [docs/HANDOFF.md](docs/HANDOFF.md) — 分阶段跨对话交接流程与模板

## 当前状态

**`v0.7.0` 已就绪（`versionCode=7`，v2 签名 Release APK `176.5 KB` / `180,686 B` < `500 KB` 红线；`WebViews: 0`，双平台 `golangci-lint` 与 Detekt 0 警告）。**

- **「晓雨 · 液态玻璃」双端 6 主题与全卡片光学体系**：推出 6 套法语气象与光影预设（**桌角微光 Lueur** / **破晓初窗 Aube** / **窗边细雨 Bruine** / **晚窗余晖 Crépuscule** / **星晴蓝调 Heure Bleue** / **无云夜雨 Serein**）；Web 端采用零构建 CSS Liquid Glass（自定义玻璃下拉、全宽 Apple Shortcuts 风格快捷指令画廊、按系统映射实体键帽、Studio 1:1 实时镜像预览）；Android/LX04 端采用零模糊纯矢量光学玻璃重绘全 12 类卡片（含 4 卡片 Apple Weather 天气矩阵、状态栏左侧主机电量胶囊与零轮询页 60s 轻量保活、亮色自动压深对比度与夜间计划本地自动切主题）。
- **`hotkey` 快捷键宏、`media` 滚动歌词与配置导入导出**：支持 1–5 步快捷键宏（Windows 纯 Go `SendInput` + macOS `CGO_ENABLED=0` CoreGraphics 与辅助功能检测 + Web 交互式按键录制）；`media` 卡片按需抓取免 Key LRCLIB 同步歌词（200 文件有界缓存 + Android 二分离散切行零动画）；单页模板与整套脱敏 JSON 导入导出（跨系统缺失应用柔和徽章提示 + 覆盖前自动 `.bak` 备份）。
- **按需更新提醒、macOS `ondee.app` 打包与全生态能力**：打开控制台时按需检查 GitHub 新版本与已连 Android APK 版本滞后（8h 缓存、零后台轮询）；macOS 发布升级为双击即启的 `LSUIElement` `ondee.app` 包并提供「打开配置/日志目录」快捷按钮；延续全卡片生态、自由画布网格、15 套预设、按页零轮询与多样式待机时钟。

完整规格与 LX04 实测对比见 [docs/SPEC.md](docs/SPEC.md)、[protocol/PROTOCOL.md](protocol/PROTOCOL.md) 与 [docs/LX04.md](docs/LX04.md)。

## 开源协议

[MIT](LICENSE)
