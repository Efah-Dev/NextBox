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
  <img src="https://img.shields.io/badge/sing--box-1.14.6-5B6678" alt="sing-box">
  <a href="https://t.me/nextboxofficial"><img src="https://img.shields.io/badge/Telegram-nextboxofficial-26A5E4?logo=telegram&logoColor=white" alt="Telegram"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue" alt="License"></a>
</p>

<p align="center">
  <b>简体中文</b> · <a href="README_EN.md">English</a> · <a href="https://nextbox.efah.dev/">官网</a> · <a href="https://t.me/nextboxofficial">Telegram 频道</a> · <a href="https://github.com/Efah-Dev/NextBox/releases/latest">下载</a> · <a href="https://github.com/Efah-Dev/NextBox-Android">Android 版</a>
</p>

<p align="center">
  <img src="docs/preview.png" alt="NextBox 启动页与连接页">
</p>

NextBox 是 [sing-box](https://github.com/SagerNet/sing-box) 的 Windows 图形客户端，从已经停更的
[NekoBox for PC（nekoray）](https://github.com/MatsuriDayo/nekoray) 发展而来，界面全部重做。
分流规则按顺序排成一条路径，每个连接走到哪一步、为什么，都能直接看到。
规则和备份与 [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android) 通用。

> NextBox 是独立项目，与 SagerNet / sing-box 以及 MatsuriDayo / nekoray 没有隶属或背书关系。

## 2.5.3 更新

**新增**

- 托盘菜单新增实时速度、本次连接流量和「重启 NextBox」（原来连着的，重启后自动连回）；在「设置 → 托盘菜单」里可以分别关闭
- 双色主题：「设置 → 外观 → 配色」选单色或双色；双色有 6 组预设，也可以自定义主色和副色，标题栏、主按钮、连接按钮和背景用两种颜色
- 分组代理（节点页和设置里）和 DNS 复写支持多选：分组代理可以一起测速、删除，DNS 复写可以一起启用、停用、删除
- 新建或编辑分组代理时，节点列表可以测速，并按延迟从低到高、从高到低排序
- 「设置 → 外观」新增 Mica 背景（Windows 11 22H2 及以上）：窗口背景透出一点桌面的颜色，开关立即生效

**改进**

- 切换设置分区、节点分组和分组代理时，左侧的选中条滑到新的一项，内容顺着方向切换
- 连接页里新连接淡入，断开的连接淡出
- 所有确认框按回车确定、按 Esc 取消；弹窗里打开的下拉列表按 Esc 只关列表
- 所有弹窗（新建分组代理、节点、链式代理、规则集、选择程序、备份等）换成和页面卡片一样的样子；勾选框、单选框和下拉列表也统一成应用自己的样式
- 小号的输入框、下拉框和按钮统一为同一高度
- 主题色的色块靠右排列；端口、IP 这类输入框按内容统一宽度
- 按钮换了样子：中性底色、带一点立体感，按下去会压下再弹回；鼠标移上去不再整片变粉，按钮上的光标是箭头
- 切换页面时，顶部标签的白色背景滑到新位置，页面顺着标签的方向左右切换，中间不再空白；回到看过的页面不再重播入场动画
- 节点在列表和网格之间切换时，每个节点从原来的位置移动、变形到新位置；切换按钮的滑块跟着滑过去
- 启动时等界面准备好才显示窗口，不再先出现空白和转圈
- 圆角统一为三档：控件、卡片和弹窗、胶囊
- 默认测试地址改为 gstatic（`www.gstatic.com/generate_204`）。还在用旧默认地址（Google）的会自动换过来，自己选过的不变；选 Cloudflare 时会提示：经 Cloudflare 中转的节点用它会测不通
- 启动页的落地检测直接经过当前节点，不受分流规则影响（最后一步改成直连时也一样）
- 测试地址打不开时，先用备用地址再试一次：节点能用就显示黄灯并说明是测试地址的问题，两个地址都不通才显示红灯「节点连不上」
- 落地检测失败后 3 秒自动重试一次再显示；Cloudflare 查不到落地 IP 时改用 ipinfo.io
- URL 测速：第一次请求成功就算节点可用，第二次请求偶尔失败不再记为超时
- 窗口较窄时，节点页工具栏先把搜索框收成按钮，再把「更新」「导入」收进「⋯」菜单，右边的按钮不会再被挤出窗口

**修复**

- 在「设置 → 托盘菜单」里把隐藏的项全部重新打开时，设置没有保存，开关过一会儿又自己关上
- 分组较多时，托盘菜单底部的项被挤出菜单；现在分组列表可以滚动
- 备份导出框里「其他设置」的名称被挤成两行
- 网格视图切回列表时，节点右边的按钮会闪一下
- 国旗和节点名称上下没有对齐
- 「选择程序」的刷新和浏览按钮比搜索框矮；点刷新时没有任何动画（现在图标会转，列表读完后淡入）
- 网格视图多选时，勾选框压住节点名称；正在使用的节点显示成实心圆环而不是勾选框
- 名称里带「123.45 GB」这类流量提示的节点被当成英国节点（显示英国国旗，也会被分进按国家的「英国」分组代理）

2.5.2 加入了分流最后一步改直连或分组代理、节点排序和多选，内核升级到 sing-box 1.14.6。完整记录见 [Releases](https://github.com/Efah-Dev/NextBox/releases)。

## 功能

**分流**

- 路由路径：屏蔽广告、常用场景、规则和规则集按顺序排列，拖动即可调整
- 「试一试」：输入一个网址，路径上标出它在哪一步被接住
- 规则集：把域名、IP、程序、网站分类、IP 归属地和网上的规则集归到一起，统一指定去向
- 绕过中国大陆：内置国内规则，默认经代理解析，不怕 DNS 污染
- 分组代理：按地区、关键词或手动挑选，自动选最快或手动指定

**订阅与节点**

- 支持 Base64、Clash、sing-box 格式的订阅；Clash 订阅的分组、规则和 DNS 可以一起转换，随订阅更新
- 支持 Shadowsocks、VMess、VLESS（Reality）、Trojan、Hysteria2、TUIC、AnyTLS、NaiveProxy 等协议，以及链式代理
- 延迟测试和下载测速；节点前显示国旗，可以按国家搜索
- 订阅自带的专属 DNS 只用于它自己的节点

**连接**

- 系统代理和 TUN；装上服务模式后，开 TUN 不再需要管理员身份
- 同一分组内切换节点不断开已有连接
- 启动页显示落地 IP、国家和所属网络（ASN）
- 连接页列出每个连接命中的规则和出口节点，右键就能把它加入规则

**其他**

- 密码加密的备份，和 Android 版互相导入
- 浅色 / 深色主题、自定义主题色；简体中文、繁體中文、English

所有功能和常见问题见 [功能与常见问题](FEATURES.md)。

## 下载安装

在 [Releases](https://github.com/Efah-Dev/NextBox/releases/latest) 下载 `NextBox-v<版本>-windows-amd64.zip`。
需要 64 位 Windows 10 / 11 和 WebView2 运行时（Windows 11 自带）。

1. 解压到一个有写入权限的文件夹，比如 `D:\Apps\NextBox`。NextBox 是便携版，数据就放在程序旁边，所以别放进 `C:\Program Files`。
2. 运行 `NextBox.exe`。程序没有代码签名，SmartScreen 拦下时点「更多信息 → 仍要运行」。
3. 升级时覆盖旧文件，保留 `config` 文件夹。

## 上手

1. 在「节点」页添加订阅，或者复制分享链接后按 Ctrl+V。
2. 点一个节点选中它，可以先测一下延迟。
3. 回到「启动」页点「连接」，系统代理会自动设置好。
4. 关掉窗口后 NextBox 留在托盘，右键图标可以快速切换；选「退出」才会真正关闭。

## 交流

- Telegram 频道：[t.me/nextboxofficial](https://t.me/nextboxofficial)，发布新版本和使用说明
- 遇到问题或有建议，请提 [Issue](https://github.com/Efah-Dev/NextBox/issues)

## sing-box 内核

发布包里的 `core/sing-box.exe` 由官方 sing-box 1.14.6 源码编译，没有任何修改，只编入 NextBox 用到的功能，体积约为官方版的一半。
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
  core/      内核进程、Clash API 客户端、延迟测试与下载测速
  geo/       落地 IP 与 ASN、IP 数据库、根据节点名称推测地区
  vault/     备份与本地数据加密（AES-256-GCM，与 Android 版相同）
  service/   NextBox 服务：命名管道协议、以系统权限运行内核
  sys/       系统代理、管理员权限、开机自启、全局快捷键、任务栏
  update/ i18n/ icon/ logfile/ ruleset/
frontend/src/            界面（Vue 3）
third_party/systray/     修改过的托盘库
scripts/                 编译内核与服务；sync-android.ps1 把共用代码同步到 Android 版
docs/render/             README 主页图的源文件
```

`docs/preview.png` 是真实界面配上模拟数据，用无头 Chrome / Edge 渲染：先在 `frontend` 里 `npm run build`，再运行 `node docs/render/render.mjs`。

</details>

## 致谢

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray)：NextBox 的原项目
- [SagerNet/sing-box](https://github.com/SagerNet/sing-box)：代理内核；[sing-geosite](https://github.com/SagerNet/sing-geosite)、[sing-geoip](https://github.com/SagerNet/sing-geoip)：规则集
- [Wails](https://wails.io)、[Vue](https://vuejs.org)、[fyne systray](https://github.com/fyne-io/systray)、[go-winio](https://github.com/microsoft/go-winio)、[思源黑体](https://github.com/notofonts/noto-cjk)、[Simple Icons](https://github.com/simple-icons/simple-icons)
- 由 Claude（Anthropic）协助开发

各组件的许可证见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 许可证

[GPL-3.0-or-later](LICENSE)。请在遵守所在国家或地区法律法规的前提下使用。
