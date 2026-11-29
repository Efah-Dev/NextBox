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
  <img src="https://img.shields.io/badge/sing--box-1.14.6-5B6678" alt="sing-box">
  <a href="https://t.me/nextboxofficial"><img src="https://img.shields.io/badge/Telegram-nextboxofficial-26A5E4?logo=telegram&logoColor=white" alt="Telegram"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue" alt="License"></a>
</p>

<p align="center">
  <a href="README.md">简体中文</a> · <b>English</b> · <a href="https://nextbox.efah.dev/">Website</a> · <a href="https://t.me/nextboxofficial">Telegram channel</a> · <a href="https://github.com/Efah-Dev/NextBox/releases/latest">Download</a> · <a href="https://github.com/Efah-Dev/NextBox-Android">Android</a>
</p>

<p align="center">
  <img src="docs/preview-en.png" alt="NextBox home and connections pages">
</p>

NextBox is a Windows app for the [sing-box](https://github.com/SagerNet/sing-box) proxy core. It grew out of
[NekoBox for PC (nekoray)](https://github.com/MatsuriDayo/nekoray), which is no longer maintained, and has a new interface.
Routing rules are laid out as one ordered path, so you can see which step catches a connection and why.
Rules and backups work with [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android) too.

> NextBox is an independent project, not affiliated with or endorsed by SagerNet / sing-box or MatsuriDayo / nekoray.

## What's new in 2.5.3

**New**

- The tray menu shows the live speed, the traffic of this connection and "Restart NextBox" (connects again if it was connected); each can be hidden in Settings → Tray menu
- Two-colour themes: Settings → Appearance → Colours, one colour or two; six preset pairs or two colours of your own, used by the title bar, main buttons, the connect button and the background
- Select several policy groups (nodes page and settings) to test or delete them, and several DNS overrides to turn them on or off or delete them
- The node list of a policy group being created or edited can be tested and sorted by latency, low to high or high to low
- Settings → Appearance → Mica background (Windows 11 22H2 and later): the window lets a little of the desktop's colour through; the switch applies at once

**Improved**

- Switching settings sections, node groups and policy groups, the highlight slides to the new item and the content moves in from its side
- New connections fade in and closed ones fade out
- Every confirmation takes Enter to confirm and Esc to cancel; Esc in a list opened in a dialog closes only the list
- Every dialog (new policy group, node, chain, rule-set, select programs, backup and so on) looks like the cards of the pages; check boxes, radio buttons and drop-down lists are drawn in the app's own style
- Small fields, drop-downs and buttons have one height
- The accent swatches sit on the right; fields such as ports and IP addresses have widths that fit what they hold
- New buttons: a neutral fill with a little depth that sinks in when pressed and springs back; hovering no longer turns everything pink, and the pointer over buttons is the arrow
- Switching pages, the white tab background slides to the new tab and the pages move sideways in the tab's direction with no blank moment; a page seen before does not play its entrance again
- Switching the nodes between list and grid, each node moves and reshapes from where it was; the switch's thumb slides along
- At start the window appears once its page is drawn, without a blank page and a spinner first
- Corners come in three sizes: controls, cards and dialogs, pills
- The default test URL is now gstatic (`www.gstatic.com/generate_204`). Settings still on the old default (Google) move to it; a URL you picked stays. Choosing Cloudflare shows that nodes relayed by Cloudflare fail with it
- The home page's exit check goes straight through the node in use, whatever the routing rules say (also when the last step goes direct)
- When the test URL does not open, a fallback URL is tried: if the node works the light turns yellow and says the test URL is the problem; only when both fail is it red, "Node unreachable"
- A failed exit check is retried once after 3 seconds before it shows; when Cloudflare cannot tell the exit IP, ipinfo.io is asked
- URL test: a node counts as working once the first request is answered; a failed second request no longer counts as a timeout
- In a narrow window the nodes toolbar turns the search box into a button, then moves Update and Import into the ⋯ menu, so the buttons on the right stay in the window

**Fixed**

- In Settings → Tray menu, turning the last hidden part back on was not saved, and the switch turned itself off again
- With many groups, the items at the bottom of the tray menu were pushed out of it; the group list now scrolls
- In the backup export dialog, the name "Other settings" wrapped onto two lines
- Switching from the grid back to the list, the buttons on the right of the nodes flashed
- Flags and node names were not aligned
- In "Select programs", the refresh and browse buttons were lower than the search box, and refreshing showed nothing (the icon now turns and the new list fades in)
- In the grid view, the tick boxes of multi-select covered node names, and the node in use showed a ring instead of a tick box
- Nodes with a usage note such as "123.45 GB" in their name were taken for British nodes (a British flag, and a place in a "United Kingdom" policy group)

2.5.2 brought a last routing step that can go direct or to a policy group, node sorting and multi-select, and sing-box 1.14.6. See [Releases](https://github.com/Efah-Dev/NextBox/releases) for the full history.

Every release is on the [Releases](https://github.com/Efah-Dev/NextBox/releases) page.

## Features

**Routing**

- The route path: ad blocking, common scenes, rules and rule sets in one order you can drag around
- "Try it": type a URL and the path shows the step that catches it
- Rule sets: domains, IPs, programs, site categories, IP regions and online rule sets grouped under one target
- Bypass mainland China: built-in rules, resolved through the proxy by default so DNS poisoning does not get in
- Policy groups by region, keyword or hand-picked, using the fastest node or a chosen one

**Subscriptions and nodes**

- Base64, Clash and sing-box subscriptions; a Clash subscription's groups, rules and DNS can come along and update with it
- Shadowsocks, VMess, VLESS (Reality), Trojan, Hysteria2, TUIC, AnyTLS, NaiveProxy and more, plus proxy chains
- Latency and download speed tests; flags in front of nodes, search by country
- A subscription's own DNS server is used for its nodes only

**Connecting**

- System proxy and TUN; with service mode installed, TUN no longer needs administrator rights
- Switching nodes within a group keeps open connections alive
- The home page shows the exit IP, country and network (ASN)
- The connections page shows the rule and exit node of every connection; right-click to turn it into a rule

**More**

- Password-protected backups that move between Windows and Android
- Light and dark themes, your own accent color; Simplified Chinese, Traditional Chinese, English

The full list and an FAQ are in [Features and FAQ](FEATURES_EN.md).

## Download

Get `NextBox-v<version>-windows-amd64.zip` from [Releases](https://github.com/Efah-Dev/NextBox/releases/latest).
You need 64-bit Windows 10 / 11 and the WebView2 runtime (built into Windows 11).

1. Extract it to a folder you can write to, such as `D:\Apps\NextBox`. NextBox is portable and keeps its data next to the program, so not `C:\Program Files`.
2. Run `NextBox.exe`. It is not code-signed: if SmartScreen stops it, choose *More info → Run anyway*.
3. To upgrade, replace the files and keep the `config` folder.

## Getting started

1. Add a subscription on the Nodes page, or copy a share link and press Ctrl+V.
2. Click a node to select it; you can test its latency first.
3. Go back to Home and click the connect button. The system proxy is set for you.
4. Closing the window leaves NextBox in the tray; right-click the icon for quick switches, and pick *Exit* to really close it.

## Community

- Telegram channel: [t.me/nextboxofficial](https://t.me/nextboxofficial), for new releases and how-tos
- Problems and ideas go to [Issues](https://github.com/Efah-Dev/NextBox/issues)

## sing-box core

`core/sing-box.exe` in the release is built from the official sing-box 1.14.6 source without changes, with only the features NextBox uses,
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
  core/      core process, Clash API client, latency and speed tests
  geo/       exit IP and ASN, IP database, regions from node names
  vault/     backup and local data encryption (AES-256-GCM, same as Android)
  service/   the NextBox service: named pipe protocol, runs the core as SYSTEM
  sys/       system proxy, elevation, autostart, hotkeys, taskbar
  update/ i18n/ icon/ logfile/ ruleset/
frontend/src/            UI (Vue 3)
third_party/systray/     a modified tray library
scripts/                 core and service builds; sync-android.ps1 copies shared code to the Android app
docs/render/             source of the README images
```

`docs/preview.png` is the real UI with sample data, rendered with headless Chrome / Edge: run `npm run build` in `frontend`, then `node docs/render/render.mjs`.

</details>

## Thanks

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray), the project NextBox started from
- [SagerNet/sing-box](https://github.com/SagerNet/sing-box), the proxy core; [sing-geosite](https://github.com/SagerNet/sing-geosite) and [sing-geoip](https://github.com/SagerNet/sing-geoip), the rule sets
- [Wails](https://wails.io), [Vue](https://vuejs.org), [fyne systray](https://github.com/fyne-io/systray), [go-winio](https://github.com/microsoft/go-winio), [Noto Sans SC](https://github.com/notofonts/noto-cjk), [Simple Icons](https://github.com/simple-icons/simple-icons)
- Developed with help from Claude (Anthropic)

Licenses of all components are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## License

[GPL-3.0-or-later](LICENSE). Use it in line with the laws where you live.
