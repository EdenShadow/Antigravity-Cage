<div align="center">

<h1>Antigravity Cage</h1>

<p><strong>笼门还锁着，Gemini 娘的纸飞机已经飞出来了。</strong></p>

<img src="assets/gemini-cage.webp" width="360" alt="蓝紫色头发的 Gemini 娘坐在上锁的天文台鸟笼里，把一架画着星星的纸飞机放出栏杆。" />

<p>
  <img src="https://img.shields.io/badge/macOS_14%2B-Apple_Silicon-405892" alt="macOS 14 及以上，Apple Silicon 已验证" />
  <img src="https://img.shields.io/badge/guest-Debian_13-48568b" alt="Debian 13 客机" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT 许可证" /></a>
</p>

</div>

Antigravity Cage 把 **Google Antigravity Desktop** 装进你 Mac 上的一台 Debian 虚拟机。它沿用 Claude Cage 的工作台，把桌面客户端和账号管理换成了 Antigravity。你可以在同一个窗口打开编辑器、终端和浏览器，也可以把工作账号和个人账号的桌面并排放在一起。[原版 Claude Cage](https://github.com/Lee-xeo/Claude-Cage)

## 笼子里有什么

- **各自登录的桌面。** 在「Antigravity 账号管理」里建两个桌面，分别备注为「工作」和「个人」。在哪个桌面里点 **Continue with Google**，Google 登录页就在哪个桌面的 Firefox 里打开。每个桌面各自保存应用资料、浏览器配置和密钥环，下次打开可以接着用。
- **CLI 切换账号与独立出口。** `cage account list` 查看账号，`cage account use 2` 切换后用 `cage agy` 启动；`cage account run 1` 可单次指定账号。每个账号可绑定代理，授权、CLI 和额度查询共用该出口。账号卡片按模型显示剩余额度与重置时间。[账号与 CLI 用法](docs/guide/accounts.md#antigravity-账号与-cli-切换)
- **自己挑选的项目。** 想让 Antigravity 改哪个仓库，就在 Cage 里打开对应的项目文件夹。桌面和终端可以处理共享文件，修改会写回 Mac 上的原文件。
- **按桌面选择的网络出口。** 默认跟随 Cage 环境的网络设置。如果已经导入代理节点，可以先关闭一个编号桌面，为它选好出口，再重新打开。

## 下载 macOS 应用

[下载 Apple Silicon 安装包（DMG）](https://github.com/EdenShadow/Antigravity-Cage/releases/download/v0.2.3/Antigravity-Cage-0.2.3-macOS-arm64.dmg) · [版本说明与 SHA-256 校验值](https://github.com/EdenShadow/Antigravity-Cage/releases/tag/v0.2.3)

需要 macOS 14 或更高版本。打开 DMG，把 **Antigravity Cage** 拖入「应用程序」。此构建使用本地临时签名，未经 Apple 公证。

## 从源码构建

当前已在 **Apple Silicon Mac** 上构建和验证，应用要求 **macOS 14 或更高版本**。构建需要 Xcode Command Line Tools、Go、Node.js 和 uv。工具链版本与常见构建问题见[构建说明](.github/CONTRIBUTING.md#工作台构建)。

```sh
git clone https://github.com/EdenShadow/Antigravity-Cage.git
cd Antigravity-Cage
CAGE_BUILD_OUTPUT="$PWD/Antigravity Cage.app" bash scripts/build-app.sh
open "./Antigravity Cage.app"
```

## 第一次打开

1. **启动 Cage 环境。** 首次打开时设置本地工作台密码，按向导选择存储位置、配置网络并启动 Debian 环境。这个密码用来解锁本机资料。
2. **安装 Antigravity。** 从侧栏打开 **Antigravity Desktop**，点「下载并安装」。Cage 从 Google 官方发布地址取得客户端，校验 SHA-256 后安装到客机。
3. **登录第一个 Google 账号。** 在桌面欢迎页点 **Continue with Google**，在弹出的 Firefox 中完成授权，再返回 Antigravity。要加第二个账号，打开侧栏的 **Antigravity 账号管理 → 添加账号**。[Google 登录说明](https://antigravity.google/docs/install)

## 隔离到哪一层

工作台窗口运行在 Mac 上，Antigravity 和登录用的 Firefox 运行在 Debian 虚拟机里。工作台里的多个账号各有独立的登录资料和显示会话，但共用一个 Debian 客机用户和文件系统。如果两个项目需要操作系统级隔离，应放进不同的虚拟机。已经共享给客机的文件夹可以被修改和删除。

Antigravity Cage 使用自己的 macOS 应用标识，配置保存在 `~/.antigravity-cage/config.json`，可以与原版 Claude Cage 并用。

## 项目来源

这是基于 Claude Cage 的社区项目。工作台、虚拟机和桌面查看器来自上游，本仓库适配了 Google 登录、多账号桌面和隔离版图标。桌面安装脚本在 `internal/cage/`，账号实例管理在 `internal/workbench/`，界面在 `ui/src/`。[Claude Cage 源码](https://github.com/Lee-xeo/Claude-Cage)

Google Antigravity 和 Gemini 为 Google 的产品与品牌。首页的「Gemini 娘」是本项目创作的角色插画。代码及第三方组件的许可见 [LICENSE](LICENSE)、[NOTICE](NOTICE) 和 [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES)。

## Cage 原工作台的多语言说明

[简体中文](README.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [العربية](README.ar.md) · [فارسی](README.fa.md) · [한국어](README.ko.md) · [Español](README.es.md) · [မြန်မာဘာသာ](README.my.md) · [Беларуская](README.be.md) · [پښتو](README.ps.md) · [دری](README.prs.md) · [አማርኛ](README.am.md) · [Soomaali](README.so.md) · [ትግርኛ](README.ti.md) · [Français](README.fr.md)
