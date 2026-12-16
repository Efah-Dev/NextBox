<p align="center">
  <img src="docs/logo.png" width="120" alt="NextBox logo">
</p>

<h1 align="center">NextBox</h1>

<p align="center">
  基于 sing-box 内核的 Windows 代理客户端
</p>

<p align="center">
  <a href="https://github.com/Efah-Dev/NextBox/releases/latest"><img src="https://img.shields.io/github/v/release/Efah-Dev/NextBox?label=Release&color=f472b6" alt="Release"></a>
  <a href="https://github.com/Efah-Dev/NextBox/releases"><img src="https://img.shields.io/github/downloads/Efah-Dev/NextBox/total?label=Downloads&color=8b8cf8" alt="Downloads"></a>
  <a href="https://github.com/Efah-Dev/NextBox/actions/workflows/build.yml"><img src="https://img.shields.io/github/actions/workflow/status/Efah-Dev/NextBox/build.yml?branch=main&label=Build" alt="Build"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%2F%2011-0078D4" alt="Platform">
  <img src="https://img.shields.io/badge/sing--box-1.14.9-5B6678" alt="sing-box">
  <a href="https://t.me/nextboxofficial"><img src="https://img.shields.io/badge/Telegram-nextboxofficial-26A5E4?logo=telegram&logoColor=white" alt="Telegram"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue" alt="License"></a>
</p>

<p align="center">
  <b>简体中文</b> · <a href="README_EN.md">English</a> · <a href="https://nextbox.efah.dev/">官网</a> · <a href="https://t.me/nextboxofficial">Telegram 频道</a> · <a href="https://github.com/Efah-Dev/NextBox/releases/latest">下载</a> · <a href="https://github.com/Efah-Dev/NextBox-Android">Android 版</a>
</p>

<p align="center">
  <img src="docs/preview.png" alt="NextBox 启动页">
</p>

NextBox 是 [sing-box](https://github.com/SagerNet/sing-box) 的 Windows 图形客户端，从已经停更的
[NekoBox for PC（nekoray）](https://github.com/MatsuriDayo/nekoray) 发展而来，界面全部重做。
分流规则按顺序排成一条路径，每个连接走到哪一步、为什么，都能直接看到。
规则、备份和分享与 [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android) 通用。

> NextBox 是独立项目，与 SagerNet / sing-box 以及 MatsuriDayo / nekoray 没有隶属或背书关系。

## 功能

**分流**

- **路由路径**：屏蔽广告、常用场景、规则和规则集按顺序排成一条路径，拖动即可调整；也可以切换成卡片样式
- **试一试**：输入网址或 IP，路径上标出它停在哪一步、为什么
- **常用场景**：AI 服务、流媒体、游戏下载、绕过中国大陆一键开启；AI 服务和流媒体可以只选其中几个服务
- **规则集**：把域名、IP、程序、网站分类、IP 归属地和网上的规则集归到一起，统一指定去向
- **灵活的去向**：每一步都可以选直连、代理、屏蔽、分组代理或单个节点
- **绕过中国大陆**：内置国内规则，无需下载；默认「智能解析」，国内网站连到最近的 CDN，境外网站经代理解析，不怕 DNS 污染
- **屏蔽广告**：内置规则，也可以换用 anti-AD、AdRules 等第三方列表，每天自动更新

**分组代理**

- 按地区、名称关键词或手动挑选把节点组成分组，让不同网站走不同分组，也可以直接用一个分组连接
- 四种选择方式：延迟最低、下载最快、按顺序（前面的节点恢复后自动换回）、手动选择
- 自动选择的分组也能固定一个节点：测试照常进行但不会自动切换，固定的节点连续两次测试失败时恢复自动选择
- 按间隔或每天定时测试，换网络后马上重测

**订阅与节点**

- 支持 Base64、Clash、sing-box 格式的订阅；Clash 订阅的分组、规则和 DNS 可以一起转换，随订阅更新
- 支持 Shadowsocks、VMess、VLESS（Reality）、Trojan、Hysteria、Hysteria2、TUIC、AnyTLS、NaiveProxy、Snell、WireGuard 等协议，以及链式代理；一键生成 Cloudflare WARP 节点
- 延迟测试、下载测速、解锁检测（Netflix、Disney+、YouTube Premium、ChatGPT、Gemini、TikTok）
- 节点前显示国旗，按地区搜索；列表和网格两种视图，拖动或按延迟、速度、地区排序
- 订阅专属 DNS、节点域名 DNS 和 DNS 复写，应对要求用自己 DNS 解析节点的机场
- 节点可以指定出站网卡，适合电脑接了多条宽带

**连接**

- 系统代理和 TUN；装上服务模式后，开 TUN 不再需要管理员身份
- 同一分组内切换节点不断开已有连接
- 启动页显示落地 IP、地区、所属网络（ASN）、解锁情况和分流去向
- 连接页列出每个连接命中的规则和出口节点，右键就能把它加入规则
- 托盘菜单快速切换节点、分组和路由模式；全局快捷键

**备份与同步**

- 密码加密的备份，和 Android 版互相导入
- WebDAV 备份：立即备份、从云端恢复，或在改动后、每天自动备份
- 本机自动备份：每天保存一份，保留最近 7 份
- 局域网分享：电脑和手机在同一网络里直接传配置，用配对码确认，内容加密
- 本地保存的节点和订阅可以加密

**其他**

- 应用内更新：下载、校验、替换文件，服务模式一起更新
- 浅色 / 深色主题、自定义主题色、双色主题、背景图片、Mica 背景
- 简体中文、繁體中文、English

所有功能的详细说明和常见问题见 [功能与常见问题](FEATURES.md)，每个版本的更新内容见 [Releases](https://github.com/Efah-Dev/NextBox/releases)。

## 界面一览

<p align="center">
  <img src="docs/screens.png" alt="路由路径、分组代理、连接、数据与备份">
</p>

## 下载安装

在 [Releases](https://github.com/Efah-Dev/NextBox/releases/latest) 下载 `NextBox-v<版本>-windows-amd64.zip`。
需要 64 位 Windows 10 / 11 和 WebView2 运行时（Windows 11 自带）。

1. 解压到一个有写入权限的文件夹，比如 `D:\Apps\NextBox`。NextBox 是便携版，数据就放在程序旁边的 `config` 文件夹里，所以别放进 `C:\Program Files`。
2. 运行 `NextBox.exe`。程序没有代码签名，SmartScreen 拦下时点「更多信息 → 仍要运行」。
3. 升级：在「设置 → 关于」里检查更新，下载后自动替换。也可以手动下载新版解压覆盖，`config` 文件夹会原样保留。

## 上手

1. 在「节点」页添加订阅，或者复制分享链接后按 Ctrl+V。
2. 点一个节点选中它，可以先测一下延迟。
3. 回到「启动」页点「连接」，系统代理会自动设置好。
4. 关掉窗口后 NextBox 留在托盘，右键图标可以快速切换；选「退出」才会真正关闭。

已经在用 Android 版？在手机的「设置 → 备份与恢复」里选「分享到电脑」，再在电脑的「设置 → 数据与备份」里点「从手机接收」，输入手机上显示的配对码，节点、规则和设置就都过来了。

## 交流

- Telegram 频道：[t.me/nextboxofficial](https://t.me/nextboxofficial)，发布新版本和使用说明
- 遇到问题或有建议，请提 [Issue](https://github.com/Efah-Dev/NextBox/issues)

## sing-box 内核

发布包里的 `core/sing-box.exe` 由官方 sing-box 1.14.9 源码编译，没有任何修改，只编入 NextBox 用到的功能，体积约为官方版的一半。
`libcronet.dll` 是 NaiveProxy 需要的网络库。NextBox 生成的是 sing-box 1.12 及以上的配置格式，也可以换成更新的官方内核，
详见 [功能与常见问题](FEATURES.md#sing-box-内核)。

## 从源码编译

需要 [Go](https://go.dev/dl/) 1.25+、[Node.js](https://nodejs.org/) LTS 和 Wails CLI：

```bash
git clone https://github.com/Efah-Dev/NextBox.git
cd NextBox
go install github.com/wailsapp/wails/v2/cmd/wails@latest
wails build                                                              # build/bin/NextBox.exe
powershell -ExecutionPolicy Bypass -File scripts/build-core.ps1          # 内核，读取 ../sing-box-stable 的源码
powershell -ExecutionPolicy Bypass -File scripts/build-service.ps1       # 服务模式用的 NextBoxService.exe
go test ./...
```

开发时用 `wails dev` 热重载。每次推送和 Pull Request 都会在 GitHub Actions 上测试并编译。

<details>
<summary>目录结构</summary>

```
main.go                  程序入口：启动参数，嵌入界面文件
cmd/genicon/             生成应用图标
cmd/nextbox-service/     NextBoxService.exe（服务模式）
internal/
  app/       窗口、托盘、快捷键和界面调用的接口；版本号在 version.go
  clash/     Clash 订阅的分组、规则、DNS 转换，订阅专属 DNS 识别
  config/    生成 sing-box 1.12+ 配置
  store/     数据模型与 JSON 持久化
  link/      分享链接解析 / 导出，订阅格式解析
  sub/       订阅下载
  core/      内核进程、Clash API 客户端
  autotest/ speedtest/ unlock/   分组代理的自动测试、下载测速、解锁检测
  geo/       落地 IP 与 ASN、IP 数据库、根据节点名称推测地区
  vault/     备份与本地数据加密（AES-256-GCM，与 Android 版相同）
  backups/ webdav/ lanshare/     本机自动备份、WebDAV 备份、局域网分享
  service/   NextBox 服务：命名管道协议、以系统权限运行内核
  sys/       系统代理、管理员权限、开机自启、全局快捷键、任务栏
  update/ selfupdate/ warp/ gost/ i18n/ icon/ logfile/ ruleset/
frontend/src/            界面（Vue 3）
third_party/systray/     修改过的托盘库
scripts/                 编译内核与服务；sync-android.ps1 把共用代码同步到 Android 版
docs/render/             README 图片的源文件
```

`docs/preview.png` 和 `docs/screens.png` 是真实界面配上模拟数据，用无头 Chrome / Edge 渲染：先在 `frontend` 里 `npm run build`，再运行 `node docs/render/render.mjs`。

</details>

## 致谢

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray)：NextBox 的原项目
- [SagerNet/sing-box](https://github.com/SagerNet/sing-box)：代理内核；[sing-geosite](https://github.com/SagerNet/sing-geosite)、[sing-geoip](https://github.com/SagerNet/sing-geoip)：规则集
- [Wails](https://wails.io)、[Vue](https://vuejs.org)、[fyne systray](https://github.com/fyne-io/systray)、[go-winio](https://github.com/microsoft/go-winio)、[思源黑体](https://github.com/notofonts/noto-cjk)、[Simple Icons](https://github.com/simple-icons/simple-icons)
- 由 Claude（Anthropic）协助开发

各组件的许可证见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 许可证

[GPL-3.0-or-later](LICENSE)。请在遵守所在国家或地区法律法规的前提下使用。
