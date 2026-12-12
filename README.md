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
  <img src="docs/preview.png" alt="NextBox 启动页与连接页">
</p>

NextBox 是 [sing-box](https://github.com/SagerNet/sing-box) 的 Windows 图形客户端，从已经停更的
[NekoBox for PC（nekoray）](https://github.com/MatsuriDayo/nekoray) 发展而来，界面全部重做。
分流规则按顺序排成一条路径，每个连接走到哪一步、为什么，都能直接看到。
规则和备份与 [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android) 通用。

> NextBox 是独立项目，与 SagerNet / sing-box 以及 MatsuriDayo / nekoray 没有隶属或背书关系。

## 2.7.0 更新

**新功能**

- 分组代理里可以固定一个节点：延迟最低、下载最快、按顺序的分组都能点选节点，测试照常进行但不会自动切换；点「恢复自动」或固定的节点连续两次测试失败时恢复自动选择
- 局域网分享：「设置 → 数据与备份」可以从手机接收配置，也可以发送到手机（自动列出附近的手机，输入手机显示的配对码）；电脑总是主动连接，不受 Windows 防火墙影响；分享 5 分钟内有效、传完即关、内容加密
- WebDAV 备份：可以立即备份、从云端恢复，也可以在改动后或每天自动备份；备份可加密，手机和电脑通用
- 本机自动备份：每天第一次运行时保存一份，保留最近 7 份，可以恢复或删除
- 节点可以指定出站网卡（节点编辑，或多选后批量设置），适合电脑接了多条宽带
- 「AI 服务」「流媒体」场景可以只选其中几个服务（例如只让 Claude 走代理）；选择网站分类时显示服务图标
- 右键左侧的分组打开菜单（更新、编辑、复制订阅链接、删除失效节点、删除分组），按住拖动可以调整分组顺序；网格视图也能拖动排序
- 删除失效节点前显示将删除哪些节点，并可选择更新订阅后不再导入
- 节点页每个分组的搜索词会保留，重开软件回到上次查看的分组或分组代理；窗口大小、位置和最大化状态也会记住

**改进**

- sing-box 内核更新到 1.14.9
- 已连接时经代理获取订阅，失败再直连（也可以选总是直连或总是经代理）；获取订阅时右下角一直显示进度和已用时间，完成后在原处显示结果
- 没有开 TUN 时，连接按系统路由表选择网卡，静态路由和 IPv6 优先级生效
- 「落地与解锁」卡片的内容随窗口高度伸缩，窗口够高时多显示落地位置和网络
- 托盘菜单的打开、切换页面和折叠动画重新调整，更短更顺
- 拖动路由路径时只移动规则本身，序号保持不动
- 节点地区识别覆盖所有国家和地区（新增欧盟、爱沙尼亚等），小写代码（如 `us-01`、`[tw]`）也能识别
- Telegram 规则同时匹配 Telegram 官方 IP 段
- mieru 节点导入时说明内核不支持
- 标题栏的状态点悬停时说明颜色：绿色是系统代理，红色是 TUN 模式

**修复**

- 直连 DNS 等 DNS 服务器写成域名（如 `https://dns.alidns.com/dns-query`）时内核无法启动；现在先用 DNS 复写里的 IP，没有时用内置引导 DNS 解析
- TUN 模式下测速全部超时：测速改为绑定实际网卡
- 有背景图片时，切换到启动、节点、设置页面后左侧面板延迟模糊

## 2.6.4 更新

**新功能**

- 背景图片：「设置 → 外观」可以选一张图片作为窗口背景，卡片变为半透明；可调卡片不透明度和背景模糊
- 节点列表在协议后显示传输方式和加密（如 `WS · TLS`、`Reality`）

**改进**

- 直连 DNS 改为「加密 DNS / 系统 DNS / 自定义」三选一
- 节点地址解析失败时，节点显示「解析失败」而不是「超时」

**修复**

- 分组代理连接后先用上次测出的最快节点，并立即测试一次；此前要等到下一个测试时间，期间使用组内第一个节点
- 「无法解析节点地址」只针对正在使用的节点提示；此前分组代理中任一成员解析失败都会弹出
- 安装包不再包含 `config` 文件夹：2.6.3 的安装包带有一个空的配置文件，解压覆盖时会清空节点和订阅

## 2.6.3 更新

**修复**

- 部分机场的节点在某些宽带下连不上（提示无法解析节点地址，或测速全部超时），在其他客户端和移动数据下正常：直连 DNS 原来是普通 DNS（223.5.5.5），有的宽带会拦截普通 DNS 查询，并屏蔽部分机场的节点域名。现在直连 DNS 默认改用阿里 DNS 的加密地址（`https://223.5.5.5/dns-query`），节点域名也由它解析，不会被拦截；仍在用原默认值的设置升级后自动改过来，自己填过的保持不变
- 订阅在配置中指定的 DNS（Clash 的 `proxy-server-nameserver`，没有时为 `nameserver`）现在自动用于解析该订阅的节点地址，`hosts` 中为节点写明的地址也会生效，与 Clash 客户端一致；不需要时可在「订阅专属 DNS」中关闭
- 下载订阅的 User-Agent 不再包含 sing-box：部分机场据此下发按其自身 sing-box 版本编写的配置，与内核不兼容。现在统一获取 Clash Meta 格式；自定义的 User-Agent 不变
- 支持未声明压缩方式的 gzip / zlib 订阅内容
- Clash 订阅中经其他节点中转的节点（`dialer-proxy`）和 `relay` 组现在按链式代理连接；此前会直接连接落地服务器，通常连不上
- 订阅的 `proxy-providers` 支持 `override`（名称前后缀、跳过证书验证、UDP、中转、Hysteria 带宽）和 `exclude-type`

**改进**

- 分组代理新增「按顺序」：使用排在最前、可用的节点，前面的节点恢复后自动换回，与 Clash 的 fallback 组一致；导入 Clash 订阅时 fallback 组对应此方式
- TCP 保活改为空闲 15 秒后开始、每 30 秒一次（原为 5 分钟、75 秒），减少移动网络下长连接被断开、消息延迟
- 导入 Clash 规则时，MetaCubeX 规则库的 mrs 规则集自动换用同一来源的 .srs；支持 `DST-PORT`、`NETWORK`、`SRC-IP-CIDR`、`DOMAIN-WILDCARD`、`PROCESS-PATH`，分流规则新增「端口」「网络协议」「来源 IP」
- 订阅默认在后台自动更新；测速超时默认 8 秒（原 5 秒，握手较慢的节点会被误判为超时）。升级后按新默认值调整，自定义的超时时间不变
- TUN 模式的 FakeIP 新装默认开启（已有的设置不变）；断开连接时清空系统 DNS 缓存，FakeIP 分配的地址不会在断开后残留，导致网页暂时打不开

## 2.6.2 更新

**新功能**

- 分组代理新增「下载最快」：先测全部节点的延迟，再对延迟最低的几个（默认 5 个）测下载速度，用最快的一个；新节点要比正在用的快 20% 以上才切换，正在用的节点不可用时立即换掉。编辑页会写出每次最多用多少流量
- 分组代理可以「每天定时」测试（例如每天 21:00，可以加多个时间点），不只是按间隔；「自动选最快」改名为「延迟最低」

**改进**

- 「订阅专属 DNS」里提供了 DNS 的订阅排在最上面，没有提供 DNS 的订阅收成一行，点开再看

**修复**

- 部分 Trojan 节点（以及 VLESS、VMess 等走 TLS 的节点）连不上，在其他客户端正常：订阅用 uTLS 库的原名写浏览器指纹（如 `fp=hellochrome_120`），内核只认 `chrome`、`firefox` 这类名字，不认识的指纹会让内核加载配置失败。现在自动换算成内核的名字，已经导入的节点生成配置时也会换算，不用重新导入
- 以 sing-box 配置格式下发的订阅（服务器按 User-Agent 识别出 sing-box 时常这样做），所有节点都超时：节点带着订阅自己 DNS 服务器的名字（`domain_resolver`），NextBox 的配置里没有这个服务器，内核加载配置失败。现在导入时去掉，节点的域名改由 NextBox 自己的 DNS 解析，已经导入的节点也一样
- 应用内更新时，标题栏的下载进度把最小化、最大化、关闭按钮挤到了下一行
- 发现新版本时，更新详情只显示了一部分（缺少中文内容和开头的说明）；现在完整显示，内容多时可以滚动

## 2.6.1 更新

**修复**

- 部分 Hysteria2 节点（以及 Hysteria、TUIC）连不上、测速超时：订阅给这些节点带了浏览器指纹（uTLS），而它们走 QUIC，内核不支持，每个连接都会失败。现在导入时去掉，已经导入的节点生成配置时也会去掉，不用重新导入
- 用证书指纹认证服务器的节点（Clash 的 `fingerprint`、Hysteria2 的 `pinSHA256`）连不上：这类节点多是自签证书，内核只能按公钥固定证书，换算不了。现在这类节点不检查证书，和「跳过证书验证」一样；更新一次订阅即可生效
- 没写 SNI 的 Trojan、VLESS 节点（常见于经 CDN 中转的 WebSocket 节点）连不上：TLS 用了服务器地址而不是网站域名。现在和 VMess 一样，没有 SNI 时用传输层的 Host
- Clash 订阅里写成 `ws-opts: v2ray-http-upgrade` 的 HTTPUpgrade 节点被当成 WebSocket，连不上
- 一些节点会让内核整个启动失败（连接失败、测速报错）：带了 NaiveProxy 不支持的 TLS 选项的 NaiveProxy 节点、没有混淆密码的 Hysteria2 节点、Xray 写法的 Vision 流控（`xtls-rprx-vision-udp443`）、Shadowsocks 加密方式的别名（如 `chacha20-poly1305`、`AEAD_AES_128_GCM`）。现在导入时自动改正，已经导入的节点生成配置时也会改正
- 支持导入 Hysteria 1 分享链接（`hysteria://`）；Clash 订阅里 TUIC 的 `reduce-rtt`、`disable-sni` 和 Shadowsocks 的 `udp-over-tcp` 现在生效
- 内核不支持的节点（TUIC v4、走 FakeTCP 的 Hysteria、未知的 Shadowsocks 加密方式）导入时说明原因，不再导入后才连不上

## 2.6.0 更新

**新增**

- 「绕过中国大陆」新增「智能解析」并设为默认：不在名单里的网站先用直连 DNS 解析，结果是国内地址就直接用（连到离你最近的 CDN 节点），否则改用远程 DNS 经代理解析
- 日志可以框选复制：选择时暂停刷新，右键可以复制选中内容、这一行或显示的全部日志
- 应用内更新：先询问再下载（连接时经代理），显示进度、可以取消；下载后校验，重启 NextBox 替换文件（装了服务的一起更新服务），更新完成后显示新版本说明
- 解锁检测：检测节点能否使用 Netflix、Disney+、YouTube Premium、ChatGPT、Gemini 和 TikTok，可以在节点菜单里检测，也可以多选一起检测
- 一键生成 Cloudflare WARP 节点（节点 → 添加）
- 支持 Snell 节点（v4、v5、v6），也能导入 Surge 配置里的 Snell 行；粘贴单个 sing-box 出站 JSON 也能导入为节点
- 规则、规则集和路由步骤（最后一步「其余流量」除外）的去向可以选单个节点；选节点窗口显示下载速度和延迟，可以测试和排序
- 「设置 → DNS」最下面新增「DNS 查询路径」：按内核实际的顺序逐步列出哪些域名由哪台 DNS 解析，随设置实时变化
- 节点页的每张分组代理卡片可以单独测这一组节点的延迟和下载速度，并按它们排序；节点旁也显示下载速度
- 「屏蔽广告」可以换规则来源：anti-AD、AdRules、217heidai（完整或精简版）、秋风广告规则；第三方列表连接后在后台下载、每天更新，下载好之前由内置列表顶上
- 启动页下半部分改为两张卡片：落地和解锁情况，以及分流去向（本次连接多少走代理、多少直连，以及用得最多的分流步骤，点一下打开分流规则），代替原来的最近日志
- 托盘菜单的节点列表可以折叠（有过渡动画），设置里可以选择托盘显示哪些分组
- 节点可以按地区和下载速度排序
- 订阅里的剩余流量、到期时间等条目标为「信息」，不能选中，也不参与测试
- 「编辑订阅」新增「节点域名 DNS」：只用来解析这个订阅的节点地址，适合要求用自己 DNS 的机场；其他订阅和网站仍用直连 DNS
- 节点地址用直连 DNS 解析失败时会提示原因，点「设置」直接打开这个订阅的编辑窗口
- DNS 复写列表显示每条覆写命中多少个节点（「含 12 个节点」），编辑时实时显示

**改进**

- sing-box 内核更新到 1.14.7
- 排序：再点一次当前排序会反向，再点一次取消；右键表头打开排序菜单。去掉了按服务器排序
- 节点很多时，网格视图的卡片高度一致、排列整齐
- 分组代理编辑框的测试按钮顺序改为：测下载 · 测下载排序 · 测延迟 · 测延迟排序；分组代理的说明更简短
- 路由路径的去向下拉列表改为 NextBox 自己的样式，总是向下展开；选了节点时显示国旗和名称（过长省略），在同一行点「更换」换节点
- 托盘菜单紧贴任务栏弹出
- 「屏蔽广告」的规则来源选择框移到去向一栏，上下居中，和去向一样向下展开；DNS 复写的「添加」按钮和输入框对齐
- 清除测速结果时淡出；更新服务时有过渡动画
- 有新版本时标题栏显示更新按钮，更新后自动消失
- 窗口隐藏到托盘时，界面停止刷新，CPU 占用更低
- 界面里的「国家」统一改为「地区」
- 托盘设置的重启提示改为「如果当前连接未断开，则自动重新连接」
- 导入备份后，指向分组代理或单个节点的规则、托盘显示的分组都对应正确
- DNS 复写现在也用来解析节点地址，优先于订阅专属 DNS；解析节点地址时总是直接查询，即使这条覆写设了经代理
- 测延迟和测下载速度解析节点地址的方式和连接时一致；有专属 DNS 的节点改用 URL 测试，不用 TCP 测试
- 链式代理的每一跳使用它所在订阅的 DNS
- 导入 Clash 订阅时默认只使用它解析节点地址的 DNS；它的远程 DNS 改为单独的选项，默认不勾选。已经在用的订阅不变

**修复**

- WireGuard 节点在当前内核上无法启动（sing-box 1.13 起需要写成 endpoint）
- 使用订阅专属远程 DNS 且选择「接管 DNS 解析」时，那个 DNS 不认识的网站（NXDOMAIN）完全打不开；分流前的查询现在改用全局远程 DNS

2.5.4 让下载测速结果长期保存，加入了清除测试结果，分组代理编辑框可以按速度排序。完整记录见 [Releases](https://github.com/Efah-Dev/NextBox/releases)。

## 功能

**分流**

- 路由路径：屏蔽广告、常用场景、规则和规则集按顺序排列，拖动即可调整
- 「试一试」：输入一个网址，路径上标出它在哪一步被接住
- 规则集：把域名、IP、程序、网站分类、IP 归属地和网上的规则集归到一起，统一指定去向
- 绕过中国大陆：内置国内规则，默认经代理解析，不怕 DNS 污染
- 分组代理：按地区、关键词或手动挑选，自动选最快或手动指定

**订阅与节点**

- 支持 Base64、Clash、sing-box 格式的订阅；Clash 订阅的分组、规则和 DNS 可以一起转换，随订阅更新
- 支持 Shadowsocks、VMess、VLESS（Reality）、Trojan、Hysteria2、TUIC、AnyTLS、NaiveProxy、Snell、WireGuard 等协议，以及链式代理；一键生成 WARP 节点
- 延迟测试和下载测速；节点前显示国旗，可以按地区搜索；检测节点能否解锁 Netflix、ChatGPT 等服务
- 订阅自带的专属 DNS 只用于它自己的节点
- 机场要求用自己的 DNS 解析节点时，在「编辑订阅」里填「节点域名 DNS」即可，不影响其他订阅和网站；DNS 复写也对节点地址生效，并显示命中几个节点

**连接**

- 系统代理和 TUN；装上服务模式后，开 TUN 不再需要管理员身份
- 同一分组内切换节点不断开已有连接
- 启动页显示落地 IP、地区和所属网络（ASN），以及解锁情况和分流去向
- 连接页列出每个连接命中的规则和出口节点，右键就能把它加入规则

**其他**

- 密码加密的备份，和 Android 版互相导入
- 应用内更新：下载、校验、替换文件，服务模式一起更新
- 浅色 / 深色主题、自定义主题色；简体中文、繁體中文、English

所有功能和常见问题见 [功能与常见问题](FEATURES.md)。

## 下载安装

在 [Releases](https://github.com/Efah-Dev/NextBox/releases/latest) 下载 `NextBox-v<版本>-windows-amd64.zip`。
需要 64 位 Windows 10 / 11 和 WebView2 运行时（Windows 11 自带）。

1. 解压到一个有写入权限的文件夹，比如 `D:\Apps\NextBox`。NextBox 是便携版，数据就放在程序旁边，所以别放进 `C:\Program Files`。
2. 运行 `NextBox.exe`。程序没有代码签名，SmartScreen 拦下时点「更多信息 → 仍要运行」。
3. 升级时覆盖旧文件，保留 `config` 文件夹；2.6.0 起也可以在「设置 → 关于」里直接更新。

## 上手

1. 在「节点」页添加订阅，或者复制分享链接后按 Ctrl+V。
2. 点一个节点选中它，可以先测一下延迟。
3. 回到「启动」页点「连接」，系统代理会自动设置好。
4. 关掉窗口后 NextBox 留在托盘，右键图标可以快速切换；选「退出」才会真正关闭。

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
