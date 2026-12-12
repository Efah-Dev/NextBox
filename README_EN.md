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
  <img src="docs/preview-en.png" alt="NextBox home and connections pages">
</p>

NextBox is a Windows app for the [sing-box](https://github.com/SagerNet/sing-box) proxy core. It grew out of
[NekoBox for PC (nekoray)](https://github.com/MatsuriDayo/nekoray), which is no longer maintained, and has a new interface.
Routing rules are laid out as one ordered path, so you can see which step catches a connection and why.
Rules and backups work with [NextBox for Android](https://github.com/Efah-Dev/NextBox-Android) too.

> NextBox is an independent project, not affiliated with or endorsed by SagerNet / sing-box or MatsuriDayo / nekoray.

## What's new in 2.7.0

**New**

- A node can be fixed in a policy group: latency, download-speed and ordered groups let you pick a member; tests go on but the group no longer switches by itself. "Back to automatic", or two failed tests of the fixed node in a row, lets the group pick again
- LAN sharing: Settings → Data and backup receives a configuration from a phone or sends one to a phone (nearby phones are listed; enter the code the phone shows). The computer always connects out, so the Windows firewall is never in the way. A share lasts 5 minutes, ends after one transfer and is encrypted
- WebDAV backups: back up now, restore from the server, or back up automatically after changes or daily; backups can be encrypted and work on phone and computer alike
- Daily local backup: one is saved the first time NextBox runs each day; the last 7 are kept and can be restored or deleted
- Nodes can use a given network adapter (node editor, or several at once), for computers with more than one connection
- The "AI services" and "Streaming" scenes can be narrowed to some services (only Claude through the proxy, say); site categories show the services' icons
- Right-click a group in the side bar for its menu (update, edit, copy the subscription link, delete dead nodes, delete the group), and drag groups to reorder them; the grid view can be sorted by dragging too
- Deleting dead nodes shows which go first, and can keep them out of later updates of the subscription
- The node page keeps each group's search and opens the group or policy groups seen last; the window's size, place and maximised state are kept too

**Improvements**

- sing-box core updated to 1.14.9
- While connected, subscriptions are fetched through the proxy, and directly if that fails (or always direct, or always proxied); a notice shows the progress and time while fetching and turns into the result
- Without TUN, connections follow the system's routes to pick the adapter: static routes and the IPv6 preference apply
- The "Exit and unlock" card stretches with the window, and shows where the exit is when there is room
- The tray menu's opening, page and folding animations are shorter and smoother
- Dragging a step of the route path moves only the step; the numbers stay
- Node regions cover every country and region (the EU, Estonia and more), and lower-case codes (`us-01`, `[tw]`) are recognised
- Telegram rules also match Telegram's own IP ranges
- mieru nodes say on import that the core does not support them
- Hovering the status dot in the title bar explains its colour: green for the system proxy, red for TUN mode

**Fixes**

- The core did not start when a DNS server such as the direct DNS was written as a name (`https://dns.alidns.com/dns-query`); its address now comes from a DNS override, else a built-in bootstrap DNS
- All latency tests timed out in TUN mode: tests now bind to the real adapter
- With a background picture, the side panel of Home, Nodes and Settings blurred late after switching pages

## What's new in 2.6.4

**New**

- Background picture: Settings → Appearance can set a picture behind the window, with see-through cards; card opacity and blur are adjustable
- The node list shows the transport and encryption after the protocol (such as `WS · TLS`, `Reality`)

**Improvements**

- The direct DNS is a choice of encrypted DNS, the system DNS or a custom server
- A node whose address cannot be resolved shows "Lookup failed" instead of a timeout

**Fixes**

- Policy groups start with the fastest node of the last test and test once right after connecting; before, they used the group's first node until the next scheduled test
- "Cannot resolve the node address" is only shown for the node in use; before, any policy group member that failed to resolve brought it up
- The package no longer contains a `config` folder: the 2.6.3 package carried an empty one, and extracting it over an installation cleared the nodes and subscriptions

## What's new in 2.6.3

**Fixes**

- Some airports' nodes could not connect on some home broadband networks (the node address could not be resolved, or every test timed out), while they worked in other clients and on mobile data: the direct DNS was plain DNS (223.5.5.5), and some broadband networks intercept plain DNS queries and block the node names of some airports. The direct DNS is now AliDNS over HTTPS (`https://223.5.5.5/dns-query`) by default, and it also resolves the node names, which can no longer be intercepted; settings that still had the old default move to it on upgrade, a server you chose stays
- The DNS a subscription names in its config (Clash `proxy-server-nameserver`, or `nameserver` without it) now resolves that subscription's node addresses by itself, and the addresses its `hosts` give its nodes apply, as in Clash clients; it can be turned off in Subscription DNS
- The subscription User-Agent no longer names sing-box: some airports then sent a config written for their own sing-box version, which the core does not accept. Subscriptions are now fetched in the Clash Meta format; a custom User-Agent stays
- Subscriptions sent gzip or zlib compressed without saying so are read
- Nodes of a Clash subscription that dial through another node (`dialer-proxy`) and `relay` groups now connect as chain proxies; before, they connected to the exit server directly, which usually failed
- A subscription's `proxy-providers` apply `override` (name prefix and suffix, skipping certificate verification, UDP, relaying, Hysteria bandwidth) and `exclude-type`

**Improvements**

- Policy groups can use "In order": the first node in the list that works, moving back when an earlier one recovers, as a Clash fallback group; fallback groups of a Clash subscription become this
- TCP keep-alive starts after 15 seconds idle and repeats every 30 (5 minutes and 75 seconds before), so long connections on mobile networks are cut and delayed less
- When Clash rules are imported, mrs rule-sets of MetaCubeX's database use the .srs of the same source; `DST-PORT`, `NETWORK`, `SRC-IP-CIDR`, `DOMAIN-WILDCARD` and `PROCESS-PATH` are converted, and rules gain Port, Network and Source IP
- Subscriptions are updated in the background by default; the latency test timeout is 8 seconds by default (5 before, which failed nodes with slow handshakes). Settings move to the new defaults on upgrade; a custom timeout stays
- FakeIP of TUN mode is on by default for new installs (existing settings stay); the system DNS cache is emptied on disconnecting, so FakeIP addresses no longer outlive the connection and leave sites unreachable for a while

## What's new in 2.6.2

**New**

- Policy groups can pick the node that downloads fastest ("Fastest download"): the latency of every node is tested first, then the download speed of the few with the lowest latency (5 by default), and the fastest is used. It moves only to a node more than 20% faster, and at once when the current one stops working. The editor shows how much traffic a test uses at most
- Policy groups can test at fixed times each day (for example 21:00; several times allowed), not only every few minutes; "Fastest" is now called "Lowest latency"

**Improved**

- Under Subscription DNS, the subscriptions with a DNS come first, and those without one are folded into one line

**Fixes**

- Some Trojan nodes (and VLESS, VMess and other TLS nodes) could not connect, though other clients used them: the subscription named the browser fingerprint by the uTLS library's own name (like `fp=hellochrome_120`), and the core, which knows only names like `chrome` and `firefox`, refused to load the config. Such names are now turned into the core's, also for nodes already imported, without importing them again
- Every node of a subscription served as a sing-box config (as servers often do when the User-Agent says sing-box) timed out: the nodes named a DNS server of that config (`domain_resolver`), which NextBox's config does not have, so the core refused to load it. It is now left out, and NextBox's own DNS resolves the nodes' server names, also for nodes already imported
- During an in-app update, the download progress in the title bar pushed the minimise, maximise and close buttons onto a second line
- The details of a new version were shown only in part (the Chinese text and the summary were missing); they are now shown in full and scroll when long

## What's new in 2.6.1

**Fixes**

- Some Hysteria2 nodes (and Hysteria, TUIC) could not connect and timed out in tests: the subscription gave them a browser fingerprint (uTLS), which the core does not support over QUIC, so every connection failed. It is now left out on import, and for nodes already imported when the config is made, without importing them again
- Nodes whose server is trusted by a certificate pin (Clash `fingerprint`, Hysteria2 `pinSHA256`) could not connect: they mostly use self-signed certificates, and the core can only pin a certificate's public key, which the pin cannot be turned into. Such nodes now skip the certificate check, as with "skip certificate verification"; update the subscription once for it to apply
- Trojan and VLESS nodes without an SNI (common for WebSocket nodes behind a CDN) could not connect: TLS used the server address instead of the site's name. As with VMess, the transport's Host is now used when there is no SNI
- HTTPUpgrade nodes of Clash subscriptions written as `ws-opts: v2ray-http-upgrade` were taken for WebSocket and could not connect
- Some nodes stopped the whole core from starting (connecting failed, tests gave errors): NaiveProxy nodes with TLS options NaiveProxy does not take, Hysteria2 nodes with an obfs but no obfs password, Xray's form of the Vision flow (`xtls-rprx-vision-udp443`), and other names of Shadowsocks methods (like `chacha20-poly1305` or `AEAD_AES_128_GCM`). They are now put right on import, and for nodes already imported when the config is made
- Hysteria 1 share links (`hysteria://`) can be imported; TUIC's `reduce-rtt` and `disable-sni` and Shadowsocks' `udp-over-tcp` of Clash subscriptions now apply
- Nodes the core does not support (TUIC v4, Hysteria over FakeTCP, unknown Shadowsocks methods) say why when imported, instead of failing after import

## What's new in 2.6.0

**New**

- "Bypass mainland China" has a smart resolve, now the default: a site on neither list is looked up with the direct DNS first and its answer kept when it is in mainland China (the CDN node nearest to you), else the remote DNS answers through the proxy
- Logs can be selected and copied: the list stands still while you select, and a right click copies the selection, the line or every line shown
- Update NextBox from the app: it asks before downloading (through the proxy while connected), shows the progress and can be cancelled; the download is checked, NextBox restarts to replace its files (the service too when it is installed) and then shows what changed
- Unlock check: whether a node can use Netflix, Disney+, YouTube Premium, ChatGPT, Gemini and TikTok, from the node menu or for several nodes at once
- Create a Cloudflare WARP node with one click (Nodes → Add)
- Snell nodes (v4, v5 and v6), also from the Snell lines of a Surge config; a single sing-box outbound pasted as JSON is imported as a node
- A rule, rule set or routing step (all but the last one, "the rest") can send its traffic to one node; the node picker shows the download speed and latency, and can test and sort them
- Settings → DNS shows the DNS query path at the bottom: step by step in the order the core goes through them, which DNS answers which domains, following the settings as you change them
- Each policy group card on the node page tests the latency and download speed of its own nodes and sorts them; its nodes show their download speed too
- "Block ads" can use other lists: anti-AD, AdRules, 217heidai (full or lite) and AWAvenue; a third-party list downloads in the background after connecting and updates once a day, and the built-in list blocks ads until it is there
- The lower half of the home page has two cards instead of the recent log: the exit with its unlock results, and how the traffic of this connection was routed (through the proxy or direct, and the routing steps used most, which open the routing rules)
- The node list of the tray menu folds away smoothly, and Settings chooses which groups it shows
- Sorting nodes by region and by download speed
- Usage and expiry entries of a subscription are marked "Info": they cannot be selected and are left out of tests
- "Edit subscription" has a node domain DNS: the DNS that looks up only this subscription's node addresses, for providers that require their own DNS; other subscriptions and sites keep the direct DNS
- When a node address cannot be looked up with the direct DNS, a hint says so and opens the subscription's settings
- The DNS override list shows how many nodes each override also resolves ("12 nodes"), and the editor shows it as you type

**Improved**

- sing-box 1.14.7
- Sorting: a click on the current sort turns it around, a second one turns it off; right-click a column header for the sort menu. Sorting by server is gone
- With many nodes, the cards of the grid view have one height and line up
- The test buttons of the policy group editor are in the order Test speed · Sort by speed · Test latency · Sort by latency, and the policy group description is shorter
- The target lists of the route path are drawn by NextBox itself and always open downwards; a node shows with its flag and a shortened name, and is changed with "Change" on its row
- The tray menu sits right against the taskbar
- The list of "Block ads" sits in the column of the targets, centred on its row, and opens downwards like them; the Add button of DNS overrides lines up with its fields
- Clearing speed results fades them out, and updating the service animates
- A new version shows as a button in the title bar, which goes away once updated
- While the window is hidden to the tray, the pages stop polling the core (less CPU)
- "Country" is now "Region" everywhere
- The restart hint of the tray settings says that a connection that was on reconnects by itself
- Backups keep the rules that point to policy groups or single nodes, and the tray groups, pointing to the right ones after an import
- DNS overrides now also resolve node addresses, before the subscription's own DNS; a node address is always looked up directly, even when the override goes through the proxy
- The latency and speed tests resolve node addresses the same way as the connection; nodes with their own DNS get a URL test instead of a TCP test
- Each hop of a chain proxy uses the DNS of its own subscription
- Adding a Clash subscription takes only its DNS for node addresses by default; its remote DNS is a separate choice, off by default. Subscriptions already using it are unchanged

**Fixed**

- WireGuard nodes could not start with the current core (sing-box 1.13 and later need them as endpoints)
- With a subscription's own remote DNS and "resolve with the remote DNS", sites that DNS did not know (NXDOMAIN) could not be opened at all: the lookup before routing now uses the global remote DNS

2.5.4 kept download speed results, added clearing test results and sorting by speed in the policy group editor. See [Releases](https://github.com/Efah-Dev/NextBox/releases) for the full history.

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
- Shadowsocks, VMess, VLESS (Reality), Trojan, Hysteria2, TUIC, AnyTLS, NaiveProxy, Snell, WireGuard and more, plus proxy chains; WARP nodes with one click
- Latency and download speed tests; flags in front of nodes, search by region; check whether a node unlocks Netflix, ChatGPT and more
- A subscription's own DNS server is used for its nodes only
- When a provider requires its own DNS for its nodes, set the node domain DNS in "Edit subscription"; other subscriptions and sites are not affected. DNS overrides also apply to node addresses and show how many nodes they cover

**Connecting**

- System proxy and TUN; with service mode installed, TUN no longer needs administrator rights
- Switching nodes within a group keeps open connections alive
- The home page shows the exit IP, region and network (ASN), what the node unlocks and how traffic was routed
- The connections page shows the rule and exit node of every connection; right-click to turn it into a rule

**More**

- Password-protected backups that move between Windows and Android
- In-app updates: download, check, replace the files, and update the service too
- Light and dark themes, your own accent color; Simplified Chinese, Traditional Chinese, English

The full list and an FAQ are in [Features and FAQ](FEATURES_EN.md).

## Download

Get `NextBox-v<version>-windows-amd64.zip` from [Releases](https://github.com/Efah-Dev/NextBox/releases/latest).
You need 64-bit Windows 10 / 11 and the WebView2 runtime (built into Windows 11).

1. Extract it to a folder you can write to, such as `D:\Apps\NextBox`. NextBox is portable and keeps its data next to the program, so not `C:\Program Files`.
2. Run `NextBox.exe`. It is not code-signed: if SmartScreen stops it, choose *More info → Run anyway*.
3. To upgrade, replace the files and keep the `config` folder; from 2.6.0 on, *Settings → About* can also update NextBox.

## Getting started

1. Add a subscription on the Nodes page, or copy a share link and press Ctrl+V.
2. Click a node to select it; you can test its latency first.
3. Go back to Home and click the connect button. The system proxy is set for you.
4. Closing the window leaves NextBox in the tray; right-click the icon for quick switches, and pick *Exit* to really close it.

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
