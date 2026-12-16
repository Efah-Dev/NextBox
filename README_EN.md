<p align="center">
  <img src="docs/logo.png" width="120" alt="NextBox logo">
</p>

<h1 align="center">NextBox</h1>

<p align="center">
  A Windows proxy client built on sing-box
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
  <a href="README.md">简体中文</a> · <b>English</b> · <a href="https://nextbox.efah.dev/">Website</a> · <a href="https://t.me/nextboxofficial">Telegram channel</a> · <a href="https://github.com/Efah-Dev/NextBox/releases/latest">Download</a> · <a href="https://github.com/Efah-Dev/NextBox-Android">Android</a>
</p>

<p align="center">
  <img src="docs/preview-en.png" alt="NextBox home page">
</p>

NextBox is a Windows app for the [sing-box](https://github.com/SagerNet/sing-box) proxy core. It grew out of
[NekoBox for PC (nekoray)](https://github.com/MatsuriDayo/nekoray), which is no longer maintained, and has a new interface.
Routing rules are laid out as one ordered path, so you can see which step catches a connection and why.
Rules, backups and sharing work with [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android) too.

> NextBox is an independent project, not affiliated with or endorsed by SagerNet / sing-box or MatsuriDayo / nekoray.

## Features

**Routing**

- **Route path**: ad blocking, common scenes, rules and rule sets in one ordered path you can drag around; a card view is there too
- **Try it**: type a URL or IP and the path shows the step it stops at, and why
- **Common scenes**: AI services, streaming, game downloads and bypassing mainland China, each with one switch; for AI and streaming you can pick just some services
- **Rule sets**: domains, IPs, programs, site categories, IP regions and online rule sets grouped under one target
- **Any target**: every step can go direct, through the proxy, be blocked, or use a policy group or a single node
- **Bypass mainland China**: built-in rules, nothing to download; the default *Smart resolve* sends Chinese sites to the nearest CDN and resolves foreign ones through the proxy, out of reach of DNS poisoning
- **Ad blocking**: built-in rules, or third-party lists such as anti-AD and AdRules, updated daily

**Policy groups**

- Group nodes by region, name keyword or by hand, send different sites through different groups, or connect through a group directly
- Four ways to choose: lowest latency, fastest download, in order (an earlier node is used again once it recovers), or your pick
- Pin a node in an automatic group: tests go on, but the group no longer switches by itself; two failed tests of the pinned node in a row hand the choice back
- Tests run at an interval or at set times each day, and again right after the network changes

**Subscriptions and nodes**

- Base64, Clash and sing-box subscriptions; a Clash subscription's groups, rules and DNS can come along and update with it
- Shadowsocks, VMess, VLESS (Reality), Trojan, Hysteria, Hysteria2, TUIC, AnyTLS, NaiveProxy, Snell, WireGuard and more, plus proxy chains; Cloudflare WARP nodes with one click
- Latency tests, download speed tests and unlock checks (Netflix, Disney+, YouTube Premium, ChatGPT, Gemini, TikTok)
- Flags in front of nodes and search by region; list and grid views, sorted by hand or by latency, speed or region
- Subscription DNS, node domain DNS and DNS overrides for providers that require their own DNS for their nodes
- Each node can go out through a chosen network adapter, for computers with more than one internet line

**Connecting**

- System proxy and TUN; with service mode installed, TUN no longer needs administrator rights
- Switching nodes within a group keeps open connections alive
- The home page shows the exit IP, region and network (ASN), what the node unlocks and how traffic was routed
- The connections page shows the rule and exit node of every connection; right-click to turn it into a rule
- A tray menu to switch nodes, groups and route modes; global hotkeys

**Backup and sync**

- Password-protected backups that move between Windows and Android
- WebDAV backups: back up now, restore from the cloud, or back up automatically after changes or daily
- Daily local backups, the last 7 kept
- LAN sharing: pass the configuration straight between computer and phone on the same network, confirmed with a pairing code and encrypted
- Nodes and subscriptions can be stored encrypted

**More**

- In-app updates: download, check, replace the files, and update the service too
- Light and dark themes, your own accent color, two-color themes, a background picture, Mica
- Simplified Chinese, Traditional Chinese, English

Every feature in detail, and an FAQ, are in [Features and FAQ](FEATURES_EN.md); what changed in each version is in [Releases](https://github.com/Efah-Dev/NextBox/releases).

## A look around

<p align="center">
  <img src="docs/screens-en.png" alt="Route path, policy groups, connections, data and backup">
</p>

## Download

Get `NextBox-v<version>-windows-amd64.zip` from [Releases](https://github.com/Efah-Dev/NextBox/releases/latest).
You need 64-bit Windows 10 / 11 and the WebView2 runtime (built into Windows 11).

1. Extract it to a folder you can write to, such as `D:\Apps\NextBox`. NextBox is portable and keeps its data in the `config` folder next to the program, so not `C:\Program Files`.
2. Run `NextBox.exe`. It is not code-signed: if SmartScreen stops it, choose *More info → Run anyway*.
3. To upgrade, check for updates in *Settings → About*; NextBox downloads the new version and replaces its files. You can also extract a new release over the old one: the `config` folder stays as it is.

## Getting started

1. Add a subscription on the Nodes page, or copy a share link and press Ctrl+V.
2. Click a node to select it; you can test its latency first.
3. Go back to Home and click the connect button. The system proxy is set for you.
4. Closing the window leaves NextBox in the tray; right-click the icon for quick switches, and pick *Exit* to really close it.

Already using the Android app? Choose *Share to computer* in *Settings → Backup and restore* on the phone, then *Receive from phone* in *Settings → Data & backup* on the computer and enter the pairing code the phone shows: your nodes, rules and settings come across.

## Community

- Telegram channel: [t.me/nextboxofficial](https://t.me/nextboxofficial), for new releases and how-tos
- Problems and ideas go to [Issues](https://github.com/Efah-Dev/NextBox/issues)

## sing-box core

`core/sing-box.exe` in the release is built from the official sing-box 1.14.9 source without changes, with only the features NextBox uses,
about half the size of the official build. `libcronet.dll` is the network library NaiveProxy needs. NextBox writes sing-box 1.12+ configs,
so a newer official core works too; see [Features and FAQ](FEATURES_EN.md#sing-box-core).

## Building from source

You need [Go](https://go.dev/dl/) 1.25+, [Node.js](https://nodejs.org/) LTS and the Wails CLI:

```bash
git clone https://github.com/Efah-Dev/NextBox.git
cd NextBox
go install github.com/wailsapp/wails/v2/cmd/wails@latest
wails build                                                              # build/bin/NextBox.exe
powershell -ExecutionPolicy Bypass -File scripts/build-core.ps1          # the core, from the source in ../sing-box-stable
powershell -ExecutionPolicy Bypass -File scripts/build-service.ps1       # NextBoxService.exe for service mode
go test ./...
```

Use `wails dev` for hot reload. Every push and pull request is tested and built on GitHub Actions.

<details>
<summary>Layout</summary>

```
main.go                  entry point: start arguments, embedded UI files
cmd/genicon/             generates the app icon
cmd/nextbox-service/     NextBoxService.exe (service mode)
internal/
  app/       window, tray, hotkeys and the API the UI calls; the version is in version.go
  clash/     Clash groups, rules and DNS conversion, subscription DNS
  config/    sing-box 1.12+ config generation
  store/     data model and JSON storage
  link/      share links in and out, subscription formats
  sub/       subscription downloads
  core/      core process, Clash API client
  autotest/ speedtest/ unlock/   policy group tests, download speed tests, unlock checks
  geo/       exit IP and ASN, IP database, regions from node names
  vault/     backup and local data encryption (AES-256-GCM, same as Android)
  backups/ webdav/ lanshare/     daily local backups, WebDAV backups, LAN sharing
  service/   the NextBox service: named pipe protocol, runs the core as SYSTEM
  sys/       system proxy, elevation, autostart, hotkeys, taskbar
  update/ selfupdate/ warp/ gost/ i18n/ icon/ logfile/ ruleset/
frontend/src/            UI (Vue 3)
third_party/systray/     a modified tray library
scripts/                 core and service builds; sync-android.ps1 copies shared code to the Android app
docs/render/             source of the README images
```

`docs/preview.png` and `docs/screens.png` are the real UI with sample data, rendered with headless Chrome / Edge: run `npm run build` in `frontend`, then `node docs/render/render.mjs`.

</details>

## Thanks

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray), the project NextBox started from
- [SagerNet/sing-box](https://github.com/SagerNet/sing-box), the proxy core; [sing-geosite](https://github.com/SagerNet/sing-geosite) and [sing-geoip](https://github.com/SagerNet/sing-geoip), the rule sets
- [Wails](https://wails.io), [Vue](https://vuejs.org), [fyne systray](https://github.com/fyne-io/systray), [go-winio](https://github.com/microsoft/go-winio), [Noto Sans SC](https://github.com/notofonts/noto-cjk), [Simple Icons](https://github.com/simple-icons/simple-icons)
- Developed with help from Claude (Anthropic)

Licenses of all components are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## License

[GPL-3.0-or-later](LICENSE). Use it in line with the laws where you live.
