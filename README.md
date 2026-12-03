# Antigravity Cage

这个版本直接修改了 Claude-Cage 原工作台。macOS 窗口、项目侧栏、终端、浏览器、设置、代理和桌面查看器沿用 Cage。原来的 Claude Desktop 和 Claude 账号管理入口已接入 Google Antigravity。

## 在本机打开

从 GitHub 克隆项目后，先按下方的「构建」步骤生成 macOS 应用。

1. 双击本目录的 **Antigravity Cage.app**。首次使用时，按 Cage 原有向导设置本地工作台密码、初始化 Debian 环境并选择网络。
2. 从侧栏打开 **Antigravity Desktop**，选择「下载并安装」。客户端从 Google 官方发布地址获取，安装前校验 SHA-256。
3. 在桌面欢迎页点击 **Continue with Google**。在这个桌面的 Firefox 中完成 Google 登录，按提示返回 Antigravity。

要使用另一个账号，打开侧栏的 **Antigravity 账号管理**，点击「添加账号」。可填写备注、打开桌面、改名、关闭或删除实例。默认桌面和编号桌面沿用 Cage 的查看器，支持从侧栏切换及并排打开。已导入代理节点时，可为关闭的编号桌面选择账号出口。

Cage 工作台密码用于解锁本地资料。Google 身份与授权由虚拟机中的官方应用管理，账号列表展示本机备注和桌面运行状态。

## 隔离范围

同一个 Cage Debian 虚拟机承载多个桌面实例。每个实例使用独立的应用资料、浏览器配置、显示会话和密钥环。同一实例重开后继续使用原登录。项目共享范围由 Cage 的项目设置控制。编号实例属于同一客机用户；需要不同操作系统安全边界的任务应使用不同虚拟机。

macOS 版本使用单独的应用标识和 `~/.antigravity-cage/config.json`。已有 Claude Cage 的应用、配置和登录资料仍在原位置。当前应用包已在 Apple Silicon 上构建，要求 macOS 14 或更新版本。

## 构建

从本目录运行原项目的打包脚本。需要 Xcode Command Line Tools、Go、Node.js 和 uv。

```sh
CAGE_BUILD_OUTPUT="$PWD/Antigravity Cage.app" bash scripts/build-app.sh
```

桌面适配位于 `internal/cage/`，账号实例沿用 `internal/workbench/desktop_registry.go` 和 `internal/workbench/linux-account-desktop.sh`。界面修改位于 `ui/src/`。Google Antigravity 及图标归 Google 所有，其他组件的授权见 LICENSE、NOTICE 和 THIRD_PARTY_LICENSES。[Google 登录说明](https://antigravity.google/docs/install) · [Google 官方桌面版本](https://antigravity.google/releases?tab=hub&version=2.36.0)

## Cage 原工作台的多语言说明

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [العربية](README.ar.md) · [فارسی](README.fa.md) · [한국어](README.ko.md) · [Español](README.es.md) · [မြန်မာဘာသာ](README.my.md) · [Беларуская](README.be.md) · [پښتو](README.ps.md) · [دری](README.prs.md) · [አማርኛ](README.am.md) · [Soomaali](README.so.md) · [ትግርኛ](README.ti.md) · [Français](README.fr.md)
