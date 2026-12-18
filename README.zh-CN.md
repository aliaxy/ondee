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

## 性能红线

以下指标作为每个版本必须守住的硬性约束：

| 组件                    | 常驻内存      | 活跃 CPU            | 空闲 CPU              |
| :---------------------- | :------------ | :------------------ | :-------------------- |
| 桌面服务端 (Go)         | `< 15 MB` RSS | `< 0.5%`            | `0.0%`（无客户端）    |
| Android 客户端 (Kotlin) | `< 30 MB` PSS | `< 3%` (Cortex-A35) | `< 0.5%`（时钟/熄屏） |
| Android 发布 APK        | `< 500 KB`    | —                   | —                     |

## 项目结构

```text
ondee/
├── devenv.yaml / devenv.nix / devenv/   # devenv 2.x 开发环境（默认 Go；-P android 按需拉取 SDK）
├── protocol/                            # 通信协议、配对流程与原生原语规范
├── docs/                                # 产品规格、架构设计与参考设备说明（LX04）
├── server/                              # Go 服务端（Win + Mac，零构建 go:embed 网页管理页）
├── android/                             # Kotlin + Gradle 原生 Android 客户端（纯 View）
└── scripts/                             # 辅助脚本（交叉编译、LHM 自启、LX04 精简）
```

## 开发快速开始

### 使用 `devenv`（Nix / direnv）

```bash
# 默认轻量开发壳（Go、golangci-lint、treefmt、git-hooks）
devenv shell

# 开发 Android 端时按需加载 JDK、Android SDK 与 adb
devenv --profile android shell

# 构建本机与 Windows 可执行文件
devenv tasks run server:build
devenv tasks run server:build:windows
```

### 不使用 Nix

标准工具链同样可以直接构建：

- **服务端**：在 `server/` 目录使用 Go 1.24+（`go test ./...`、`go build ./cmd/ondee`）
- **Android 端**：在 `android/` 目录使用 JDK 17 + Android SDK Platform 35 + Gradle

## 文档导航

- [docs/SPEC.md](docs/SPEC.md) — 完整 V1 产品与架构规格（含实现路线图）
- [protocol/PROTOCOL.md](protocol/PROTOCOL.md) — 通信协议、6 位码配对流程与原生 UI 原语
- [docs/LX04.md](docs/LX04.md) — 参考低端设备说明（小米小爱触屏音箱 LX04 / MT8167）
- [docs/HANDOFF.md](docs/HANDOFF.md) — 分阶段跨对话交接流程与模板

## 当前状态

已完成架构规格、协议草案与开发环境脚手架，即将进入实现阶段。详见 [docs/SPEC.md](docs/SPEC.md)。

## 开源协议

[MIT](LICENSE)
