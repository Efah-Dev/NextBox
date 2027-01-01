<p align="center">
  <img src="docs/logo.png" width="120" alt="NextBox logo">
</p>

<h1 align="center">NextBox</h1>

<p align="center">
  基于 sing-box 的 Windows 代理客户端
</p>

<p align="center">
  <a href="https://github.com/Efah-Dev/NextBox/releases/latest"><img src="https://img.shields.io/github/v/release/Efah-Dev/NextBox?label=Release&color=f472b6" alt="Release"></a>
  <a href="https://github.com/Efah-Dev/NextBox/releases"><img src="https://img.shields.io/github/downloads/Efah-Dev/NextBox/total?label=Downloads&color=8b8cf8" alt="Downloads"></a>
  <a href="https://github.com/Efah-Dev/NextBox/actions/workflows/build.yml"><img src="https://img.shields.io/github/actions/workflow/status/Efah-Dev/NextBox/build.yml?branch=main&label=Build" alt="Build"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%2F%2011-0078D4" alt="Platform">
  <a href="https://github.com/Efah-Dev/NextBox-core"><img src="https://img.shields.io/badge/NextBox--core-1.0.6-5B6678" alt="NextBox-core"></a>
  <a href="https://t.me/nextboxofficial"><img src="https://img.shields.io/badge/Telegram-nextboxofficial-26A5E4?logo=telegram&logoColor=white" alt="Telegram"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue" alt="License"></a>
</p>

<p align="center">
  <b>简体中文</b> · <a href="README_EN.md">English</a> · <a href="https://nextbox.efah.dev/">官网</a> · <a href="https://t.me/nextboxofficial">Telegram 频道</a> · <a href="https://github.com/Efah-Dev/NextBox/releases/latest">下载</a> · <a href="https://github.com/Efah-Dev/NextBox-Android">Android 版</a> · <a href="FEATURES.md">功能与常见问题</a>
</p>

<p align="center">
  <img src="docs/screens/home.png" width="49%" alt="启动页">
  <img src="docs/screens/nodes.png" width="49%" alt="节点页">
</p>
<p align="center">
  <img src="docs/screens/route.png" width="49%" alt="分流规则">
  <img src="docs/screens/dark.png" width="49%" alt="深色主题">
</p>

<p align="center"><sub>截图中的节点、地址和流量均为示例数据。</sub></p>

NextBox 是 [sing-box](https://github.com/SagerNet/sing-box) 的 Windows 图形客户端，从已经停更的
[NekoBox for PC（nekoray）](https://github.com/MatsuriDayo/nekoray) 发展而来，界面全部重做。
分流规则按顺序排成一条路径，每个连接走到哪一步、为什么，都能直接看到。
规则、备份和分享与 [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android) 通用。

> NextBox 是独立项目，与 SagerNet / sing-box 以及 MatsuriDayo / nekoray 没有隶属或背书关系。

## 3.0 与 2.x

NextBox 3.0 是一次重写，本仓库的 `main` 分支从 3.0 开始：

- **界面**换成 Qt 6，自带运行库，不再需要 WebView2。
- **内核**换成 [NextBox-core](https://github.com/Efah-Dev/NextBox-core)：在 sing-box 的基础上增加了 VLESS 加密、XHTTP 传输、mieru、Juicity、TrustTunnel、WARP over MASQUE、AmneziaWG（各项的验证情况见 NextBox-core 的说明）。
- **3.x 必须作为新程序安装**，不能把文件解压覆盖到 2.x 的文件夹里。2.x 的节点和设置可以带过来，见[下载安装](#下载安装)。

2.x（WebView2 界面）的代码在 [`2.x` 分支](https://github.com/Efah-Dev/NextBox/tree/2.x)，最后一个版本是 [v2.7.3](https://github.com/Efah-Dev/NextBox/releases/tag/v2.7.3)，不再更新。

## 功能

**分流**

- **路由路径**：屏蔽广告、常用场景、规则和规则集按顺序排成一条路径，拖动即可调整；在顶栏的「分流」页
- **分流方案**：路由路径可以存成几套方案，随时切换；Clash 订阅带来的规则放在它自己的方案里
- **试一试**：输入网址或 IP，路径上标出它停在哪一步、为什么
- **常用场景**：AI 服务、流媒体、游戏下载、绕过中国大陆一键开启；AI 服务和流媒体可以只选其中几个服务
- **规则集**：把域名、IP、程序、网站分类、IP 归属地和网上的规则集归到一起，统一指定去向
- **灵活的去向**：每一步都可以选直连、代理、屏蔽、分组代理或单个节点
- **绕过中国大陆**：内置国内规则，无需下载；新安装默认「接管 DNS 解析」，域名经代理解析，不怕 DNS 污染，也不会泄露给国内的 DNS；想让国内网站连到最近的 CDN，可以改用「智能解析」
- **屏蔽广告**：内置规则随程序自带，第一次启动没有网络也能用；也可以换用 anti-AD、AdRules 等第三方列表，每天自动更新

**分组代理**

- 按地区、名称关键词或手动挑选把节点组成分组，让不同网站走不同分组，也可以直接用一个分组连接
- 四种选择方式：延迟最低、下载最快、按顺序（前面的节点恢复后自动换回）、手动选择
- 自动选择的分组也能固定一个节点；分组可以拖动排序
- 按间隔或每天定时测试，换网络后马上重测；WireGuard 和 WARP 成员同样参加测试

**订阅与节点**

- 支持 Base64、Clash、sing-box 格式的订阅；Clash 订阅的分组、规则和 DNS 可以一起转换，随订阅更新
- 一个订阅可以填多条链接，链接里可以带日期（`{yyyy}{mm}{dd}`）；更新时可以保留仍可用的旧节点；有来源没下载到时，它原来的节点先留着
- 节点可以收藏：更新订阅不丢，可以只看收藏，托盘菜单里排在最前
- 支持 Shadowsocks、VMess、VLESS（Reality、加密）、Trojan、Hysteria、Hysteria2、TUIC、AnyTLS、NaiveProxy、Snell、WireGuard 和 AmneziaWG（导入 .conf 文件）、OpenVPN（导入 .ovpn 文件）、mieru、Juicity、TrustTunnel 等协议，XHTTP 传输，以及链式代理；一键生成 Cloudflare WARP 节点
- 延迟测试、下载测速、解锁检测（Netflix、Disney+、YouTube Premium、ChatGPT、Gemini、TikTok）、查出口 IP
- 节点前显示国旗；搜索支持多个关键字、地区和端口（`:443`）；列表和网格两种视图，拖动或按延迟、速度、地区排序；按住 Ctrl 或 Shift 点击可以多选
- 订阅专属 DNS、节点域名 DNS 和 DNS 复写，应对要求用自己 DNS 解析节点的机场
- 节点可以指定出站网卡，适合电脑接了多条宽带
- 前置代理和落地代理：一个分组的节点先经前置节点连接，再经落地节点出去

**连接**

- 系统代理和 TUN；装上服务模式后，开 TUN 不再需要管理员身份
- 同一分组内切换节点不断开已有连接
- 启动页显示落地 IP、地区、所属网络（ASN）、解锁情况和分流去向
- 连接页列出每个连接命中的规则和出口节点，右键就能把它加入规则
- 断流监控：连接着却不通时记录经过，区分是节点、本地网络、DNS 还是内核的问题；只是到节点的旧连接断了时自动重置
- 托盘菜单快速切换节点、分组和路由模式；全局快捷键

**备份与同步**

- 密码加密的备份，和 Android 版互相导入
- WebDAV 备份：立即备份、从云端恢复，或在改动后、每天自动备份
- 本机自动备份
- 局域网分享：电脑和手机在同一网络里直接传配置，用配对码确认，内容加密
- 本地保存的节点和订阅可以加密

**其他**

- 应用内更新：下载、校验、替换文件；新版本的窗口没有出现时自动换回原来的版本
- 浅色 / 深色主题、自定义主题色、双色主题、背景图片、透明玻璃材质；界面大小可调
- 连接失败时给出错误码和处理建议；可以导出诊断报告
- 简体中文、繁體中文、English

更多说明和常见问题见 [功能与常见问题](FEATURES.md)，每个版本的更新内容见 [Releases](https://github.com/Efah-Dev/NextBox/releases)。

## 下载安装

在 [Releases](https://github.com/Efah-Dev/NextBox/releases/latest) 下载 `NextBox-v<版本>-windows-x64.zip`。需要 64 位 Windows 10 / 11。

1. 解压到一个有写入权限的**新文件夹**，比如 `D:\Apps\NextBox`。NextBox 是便携版，数据就放在程序旁边的 `config` 文件夹里，所以别放进 `C:\Program Files`。
2. 运行 `NextBox.exe`。程序没有代码签名，SmartScreen 拦下时点「更多信息 → 仍要运行」。
3. 以后升级：在「设置 → 关于」里检查更新，下载后自动替换。

**从 2.x 过来**：不要把 3.x 解压到 2.x 的文件夹里。在 2.x 的「设置 → 数据与备份」导出备份，再到 3.x 的「设置 → 备份与安全」导入，节点、分组代理、规则和设置就都过来了；也可以把 2.x 文件夹里的 `config` 文件夹整个复制到 3.x 的文件夹里。装过 2.x 服务模式的，3.x 启动后会提示更新服务，点一下即可。

## 上手

1. 在「节点」页添加订阅，或者复制分享链接后按 Ctrl+V。
2. 点一个节点选中它，可以先测一下延迟。
3. 回到「启动」页点「连接」，系统代理会自动设置好。
4. 关掉窗口后 NextBox 留在托盘，右键图标可以快速切换；选「退出」才会真正关闭。

## 交流

- Telegram 频道：[t.me/nextboxofficial](https://t.me/nextboxofficial)，发布新版本和使用说明
- 遇到问题或有建议，请提 [Issue](https://github.com/Efah-Dev/NextBox/issues)

## 内核

发布包里的 `core/NextBoxCore.exe` 由 [NextBox-core](https://github.com/Efah-Dev/NextBox-core) 的源码编译。NextBox-core 是 sing-box 的修改版，
配置格式与 sing-box 相同，只增加 NextBox 需要的协议和选项；它和 sing-box 项目没有隶属关系。`libcronet.dll` 是 NaiveProxy 需要的网络库，`wintun.dll` 是 TUN 模式需要的驱动库。

## 从源码编译

需要 [Go](https://go.dev/dl/) 1.25+、Qt 6.12（MinGW 64-bit，含 CMake 与 Ninja，默认安装在 `C:\Qt`）和 Git Bash。`ui/tools` 下的脚本需要 [Node.js](https://nodejs.org/)，只在修改翻译、图标或设置项时才用得到。

```bash
git clone https://github.com/Efah-Dev/NextBox.git
git clone https://github.com/Efah-Dev/NextBox-core.git                # 内核源码，放在 NextBox 旁边
cd NextBox
powershell -ExecutionPolicy Bypass -File scripts/build-core.ps1      # 代理内核 → build/bin/core，读取 ../NextBox-core
powershell -ExecutionPolicy Bypass -File scripts/build-service.ps1   # 服务模式用的 NextBoxService.exe
bash ui/build.sh                                                     # 界面 → ui/build
bash ui/package.sh                                                   # 主程序 + 界面 + Qt 运行库 → ui/dist，可直接运行
go test ./...
```

只看界面、不启动内核：

```bash
bash ui/run.sh --mock            # 示例数据
bash ui/run.sh --mock --dark --page nodes
```

<details>
<summary>目录结构</summary>

```
cmd/nextbox-core/        NextBox.exe（主程序）：应用的全部功能，启动界面并通过命名管道向它提供接口
cmd/nextbox-ctl/         命令行调用主程序的接口（调试用）
cmd/genapi/              从 Go 源码生成 ui/qml/Api.qml
cmd/nextbox-service/     NextBoxService.exe（服务模式）
internal/
  app/       应用逻辑
  ipc/       命名管道协议：JSON 消息、方法分发、事件
  config/    生成内核配置
  store/     节点、分组和设置的保存
  clash/ link/ sub/ core/ geo/ vault/ service/ sys/ diag/ stall/ …
ui/
  app/       C++：启动、与主程序的连接、窗口边框、托盘图标、节点列表模型
  qml/       界面：controls/ 控件，shell/ 标题栏、托盘菜单和对话框，pages/ 各页面与设置分区
  i18n/      界面文字的英文与繁体中文
  tools/     生成翻译表、设置搜索索引、图标和旗帜的脚本
  build.sh package.sh run.sh
shared/                  主程序和界面共用的数据：翻译文本、地名词表、服务和规则类型的名称
```

</details>

## 致谢

NextBox 用到了这些开源项目，感谢它们的作者。

**内核与协议**

- [SagerNet/sing-box](https://github.com/SagerNet/sing-box)：代理内核的基础
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core)：VLESS 加密和 XHTTP
- [enfein/mieru](https://github.com/enfein/mieru)、[juicity/juicity](https://github.com/juicity/juicity)、[TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)：对应的协议
- [SagerNet/cronet-go](https://github.com/SagerNet/cronet-go)：NaiveProxy
- [Diniboy1123/usque](https://github.com/Diniboy1123/usque)：WARP MASQUE 的参考实现

**规则数据**

- [SagerNet/sing-geosite](https://github.com/SagerNet/sing-geosite)、[sing-geoip](https://github.com/SagerNet/sing-geoip)：分流规则集
- 广告规则：[anti-AD](https://github.com/privacy-protection-tools/anti-ad.github.io)、[AdRules](https://github.com/Cats-Team/AdRules)、[217heidai/adblockfilters](https://github.com/217heidai/adblockfilters)、[秋风广告规则](https://github.com/TG-Twilight/AWAvenue-Ads-Rule)

**界面与程序**

- [Qt](https://www.qt.io/)：界面框架（LGPL-3.0，动态链接）
- [Twemoji](https://github.com/twitter/twemoji)：旗帜图形；[Noto Sans SC](https://github.com/notofonts/noto-cjk)：界面字体；[OpenCC](https://github.com/BYVoid/OpenCC)：繁体中文转换
- [fyne-io/systray](https://github.com/fyne-io/systray)、[go-winio](https://github.com/microsoft/go-winio)、[yaml.v3](https://github.com/go-yaml/yaml)、[gorilla/websocket](https://github.com/gorilla/websocket)、[smux](https://github.com/xtaci/smux)、[maxminddb-golang](https://github.com/oschwald/maxminddb-golang)

**来源**

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray)：NextBox 的原项目
- 由 Claude（Anthropic）协助开发

各组件的许可证见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 许可证

[GPL-3.0-or-later](LICENSE)。请在遵守所在国家或地区法律法规的前提下使用。
