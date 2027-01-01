<p align="center">
  <img src="docs/logo.png" width="120" alt="NextBox logo">
</p>

<h1 align="center">NextBox</h1>

<p align="center">
  A proxy client for Windows, built on sing-box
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
  <a href="README.md">简体中文</a> · <b>English</b> · <a href="https://nextbox.efah.dev/">Website</a> · <a href="https://t.me/nextboxofficial">Telegram</a> · <a href="https://github.com/Efah-Dev/NextBox/releases/latest">Download</a> · <a href="https://github.com/Efah-Dev/NextBox-Android">Android</a> · <a href="FEATURES_EN.md">Features &amp; FAQ</a>
</p>

<p align="center">
  <img src="docs/screens/home.png" width="49%" alt="Home">
  <img src="docs/screens/nodes.png" width="49%" alt="Nodes">
</p>
<p align="center">
  <img src="docs/screens/route.png" width="49%" alt="Routing rules">
  <img src="docs/screens/dark.png" width="49%" alt="Dark theme">
</p>

<p align="center"><sub>The nodes, addresses and traffic in the screenshots are sample data.</sub></p>

NextBox is a graphical client for [sing-box](https://github.com/SagerNet/sing-box) on Windows. It grew out of the
discontinued [NekoBox for PC (nekoray)](https://github.com/MatsuriDayo/nekoray), with an interface made anew.
Routing rules are laid out as one path in order, so you can see which step a connection stops at, and why.
Rules, backups and sharing work with [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android).

> NextBox is an independent project. It is not affiliated with or endorsed by SagerNet / sing-box or MatsuriDayo / nekoray.

## 3.0 and 2.x

NextBox 3.0 is a rewrite, and the `main` branch of this repository starts with it:

- **The interface** is Qt 6 with its own runtime files; WebView2 is no longer needed.
- **The core** is [NextBox-core](https://github.com/Efah-Dev/NextBox-core): sing-box plus VLESS encryption, the XHTTP transport, mieru, Juicity, TrustTunnel, WARP over MASQUE and AmneziaWG (how far each is verified is in NextBox-core's README).
- **3.x must be installed as a new program**, never by extracting it over a 2.x folder. The nodes and settings of 2.x can be brought along, see [Download and install](#download-and-install).

The code of 2.x (the WebView2 interface) is on the [`2.x` branch](https://github.com/Efah-Dev/NextBox/tree/2.x). Its last version is [v2.7.3](https://github.com/Efah-Dev/NextBox/releases/tag/v2.7.3); it is no longer updated.

## Features

**Routing**

- **Routing path**: ad blocking, common scenes, rules and rule sets form one path in order; drag to rearrange; on the Routing page in the top bar
- **Routing schemes**: the path can be kept as several schemes and switched at any time; the rules a Clash subscription brings go into a scheme of their own
- **Try it**: type an address or an IP and the path shows the step it stops at, and why
- **Common scenes**: AI services, streaming, game downloads and bypassing mainland China at a switch; AI services and streaming can be limited to chosen services
- **Rule sets**: domains, IPs, programs, site categories, IP regions and rule sets from the web gathered under one target
- **Any target**: every step can go direct, to the proxy, be blocked, or go to a policy group or a single node
- **Bypass mainland China**: built-in rules, nothing to download; a new install resolves names through the proxy (no DNS poisoning, and no name leaks to a DNS in mainland China); "smart resolve", which connects Chinese sites to the nearest CDN, can be chosen instead
- **Ad blocking**: built-in rules that come with the program and work on a first start without network; or third-party lists such as anti-AD and AdRules, updated daily

**Policy groups**

- Group nodes by region, by keywords in their names or by hand; send different sites to different groups, or connect with a group directly
- Four ways to choose: lowest latency, fastest download, in order (going back when an earlier node recovers), by hand
- An automatic group can be held at one node; groups can be dragged into an order of your own
- Tests at an interval or at set times of the day, and again right after the network changes; WireGuard and WARP members are tested like the others

**Subscriptions and nodes**

- Base64, Clash and sing-box subscriptions; a Clash subscription's groups, rules and DNS can be converted along and follow its updates
- A subscription can have several links, and a link can carry the date (`{yyyy}{mm}{dd}`); an update can keep old nodes that still work; when a source could not be downloaded, its earlier nodes are kept
- Favourite nodes: kept over updates, shown alone when wanted, first in the tray menu
- Shadowsocks, VMess, VLESS (Reality, encryption), Trojan, Hysteria, Hysteria2, TUIC, AnyTLS, NaiveProxy, Snell, WireGuard and AmneziaWG (import a .conf file), OpenVPN (import a .ovpn file), mieru, Juicity, TrustTunnel and more, the XHTTP transport, and chain proxies; a Cloudflare WARP node at one click
- Latency tests, download tests, unlock checks (Netflix, Disney+, YouTube Premium, ChatGPT, Gemini, TikTok), exit IP lookup
- Flags before the nodes; search by several terms, by region and by port (`:443`); list and grid views, sorted by dragging or by latency, speed or region; Ctrl + click and Shift + click pick several nodes
- A subscription's own DNS, a DNS for node addresses and DNS overrides, for providers whose nodes need their own DNS
- A node can be bound to a network adapter, for computers with more than one line
- Front and landing proxies: the nodes of a group connect through a front node first and go out through a landing node

**Connection**

- System proxy and TUN; with the service installed, TUN needs no administrator rights
- Switching nodes within a group keeps existing connections
- The home page shows the exit IP, its region and network (ASN), unlock results and where traffic goes
- The connections page shows the rule and the exit node of every connection; a right click adds it to the rules
- Stall monitor: when the connection is up but nothing gets through, it records what happened and tells node, local network, DNS and core apart; when only the old connections to the node went dead, they are reset automatically
- A tray menu for nodes, groups and the routing mode; global hotkeys

**Backup and sync**

- Password-protected backups, interchangeable with the Android app
- WebDAV backup: now, restore from the cloud, or automatically after changes and daily
- Automatic local backups
- LAN sharing: send the configuration between computer and phone on the same network, confirmed by a pairing code, encrypted
- Nodes and subscriptions can be stored encrypted

**More**

- In-app updates: download, verify, replace; when the window of the new version does not come up, the old version is put back automatically
- Light and dark themes, custom and two-colour accents, a background picture, translucent glass; the interface size can be changed
- Error codes with advice when connecting fails; a diagnostics report can be exported
- 简体中文, 繁體中文, English

More in [Features & FAQ](FEATURES_EN.md); what each version changed is in [Releases](https://github.com/Efah-Dev/NextBox/releases).

## Download and install

Download `NextBox-v<version>-windows-x64.zip` from [Releases](https://github.com/Efah-Dev/NextBox/releases/latest). 64-bit Windows 10 / 11 is required.

1. Extract it to a **new folder** you can write to, such as `D:\Apps\NextBox`. NextBox is portable and keeps its data in the `config` folder beside the program, so do not put it in `C:\Program Files`.
2. Run `NextBox.exe`. The program is not code-signed: when SmartScreen stops it, choose "More info → Run anyway".
3. Later updates: check in Settings → About; the download replaces the files by itself.

**Coming from 2.x**: do not extract 3.x into the 2.x folder. Export a backup in 2.x (Settings → Data & backup) and import it in 3.x (Settings → Backup & security): nodes, policy groups, rules and settings come along. Copying the whole `config` folder from the 2.x folder into the 3.x folder works as well. If the 2.x service is installed, 3.x asks to update it when it starts.

## Getting started

1. Add a subscription on the Nodes page, or copy a share link and press Ctrl+V.
2. Click a node to select it; test its latency first if you like.
3. Go back to Home and click Connect; the system proxy is set for you.
4. Closing the window leaves NextBox in the tray, where a right click switches quickly; Quit closes it for good.

## Community

- Telegram channel: [t.me/nextboxofficial](https://t.me/nextboxofficial), for new versions and how-tos
- Problems and suggestions: open an [issue](https://github.com/Efah-Dev/NextBox/issues)

## The core

`core/NextBoxCore.exe` in the package is built from the source of [NextBox-core](https://github.com/Efah-Dev/NextBox-core), a modified sing-box:
the configuration format is sing-box's, with only the protocols and options NextBox needs added. It is not affiliated with the sing-box project.
`libcronet.dll` is the network library NaiveProxy needs, and `wintun.dll` the driver library TUN mode needs.

## Building from source

You need [Go](https://go.dev/dl/) 1.25+, Qt 6.12 (MinGW 64-bit, with CMake and Ninja, installed in `C:\Qt` by default) and Git Bash. The scripts under `ui/tools` need [Node.js](https://nodejs.org/), and only when translations, icons or settings change.

```bash
git clone https://github.com/Efah-Dev/NextBox.git
git clone https://github.com/Efah-Dev/NextBox-core.git                # the core's source, beside NextBox
cd NextBox
powershell -ExecutionPolicy Bypass -File scripts/build-core.ps1      # the proxy core → build/bin/core, from ../NextBox-core
powershell -ExecutionPolicy Bypass -File scripts/build-service.ps1   # NextBoxService.exe for the service mode
bash ui/build.sh                                                     # the interface → ui/build
bash ui/package.sh                                                   # main program + interface + Qt runtime → ui/dist, ready to run
go test ./...
```

The interface alone, without the core:

```bash
bash ui/run.sh --mock            # sample data
bash ui/run.sh --mock --dark --page nodes
```

<details>
<summary>Layout</summary>

```
cmd/nextbox-core/        NextBox.exe (the main program): everything the app does; starts the interface and serves it over a named pipe
cmd/nextbox-ctl/         calls the main program from the command line (for debugging)
cmd/genapi/              generates ui/qml/Api.qml from the Go source
cmd/nextbox-service/     NextBoxService.exe (service mode)
internal/
  app/       the application
  ipc/       the named-pipe protocol: JSON messages, methods, events
  config/    builds the core's configuration
  store/     nodes, groups and settings on disk
  clash/ link/ sub/ core/ geo/ vault/ service/ sys/ diag/ stall/ …
ui/
  app/       C++: start-up, the connection to the main program, window frame, tray icon, node list model
  qml/       the interface: controls/, shell/ (title bar, tray menu, dialogs), pages/ (pages and settings sections)
  i18n/      English and Traditional Chinese texts
  tools/     scripts for translation tables, the settings search index, icons and flags
  build.sh package.sh run.sh
shared/                  data the main program and the interface share: translations, place names, names of services and rule kinds
```

</details>

## Credits

NextBox uses these open-source projects. Thanks to their authors.

**Core and protocols**

- [SagerNet/sing-box](https://github.com/SagerNet/sing-box): the base of the proxy core
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core): VLESS encryption and XHTTP
- [enfein/mieru](https://github.com/enfein/mieru), [juicity/juicity](https://github.com/juicity/juicity), [TrustTunnel](https://github.com/TrustTunnel/TrustTunnel): their protocols
- [SagerNet/cronet-go](https://github.com/SagerNet/cronet-go): NaiveProxy
- [Diniboy1123/usque](https://github.com/Diniboy1123/usque): the reference for WARP over MASQUE

**Rule data**

- [SagerNet/sing-geosite](https://github.com/SagerNet/sing-geosite), [sing-geoip](https://github.com/SagerNet/sing-geoip): the routing rule sets
- Ad lists: [anti-AD](https://github.com/privacy-protection-tools/anti-ad.github.io), [AdRules](https://github.com/Cats-Team/AdRules), [217heidai/adblockfilters](https://github.com/217heidai/adblockfilters), [AWAvenue Ads Rule](https://github.com/TG-Twilight/AWAvenue-Ads-Rule)

**Interface and program**

- [Qt](https://www.qt.io/): the interface framework (LGPL-3.0, dynamically linked)
- [Twemoji](https://github.com/twitter/twemoji): flags; [Noto Sans SC](https://github.com/notofonts/noto-cjk): the interface font; [OpenCC](https://github.com/BYVoid/OpenCC): Traditional Chinese conversion
- [fyne-io/systray](https://github.com/fyne-io/systray), [go-winio](https://github.com/microsoft/go-winio), [yaml.v3](https://github.com/go-yaml/yaml), [gorilla/websocket](https://github.com/gorilla/websocket), [smux](https://github.com/xtaci/smux), [maxminddb-golang](https://github.com/oschwald/maxminddb-golang)

**Origin**

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray): the project NextBox came from
- Developed with the help of Claude (Anthropic)

Licences of the components are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## License

[GPL-3.0-or-later](LICENSE). Use it in line with the laws of your country or region.
