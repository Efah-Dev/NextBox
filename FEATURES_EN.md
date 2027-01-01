# NextBox for Windows: features and FAQ

[Back to README](README_EN.md) · [简体中文](FEATURES.md)

> The descriptions on this page come from 2.7 and hold for 3.x as well. A few settings have moved or been renamed in 3.x: "Data & backup" is now "Backup & security", routing has moved out of the settings to the Routing page in the top bar, and the rules have the routing path as their only view.

- [Features](#features)
- [The core](#the-core)
- [Where data is kept](#where-data-is-kept)
- [FAQ](#faq)
- [What each version added](#what-each-version-added)

## Features

### Nodes and subscriptions

- **Protocols**: Shadowsocks (incl. ShadowTLS and Clash.Meta's gost-plugin), VMess, VLESS (incl. Reality / Vision), Trojan, Hysteria, Hysteria2, TUIC, AnyTLS, NaiveProxy, Snell (v4, v5, v6), WireGuard, AmneziaWG (with the options of AmneziaWG 3; like WireGuard, it can be imported from a .conf file), OpenVPN (import a .ovpn file), mieru, Juicity, TrustTunnel, SOCKS, HTTP; a Cloudflare WARP node can be created with one click
- **Subscriptions**: Base64 link lists, Clash / Clash.Meta YAML, sing-box JSON; a Clash subscription's proxy-providers are downloaded too; used traffic and expiry date; optional automatic updates. Updates keep your order and add new nodes at the end; when a source could not be downloaded, its earlier nodes are kept and the subscription says "Read in part"; a node of your own is not taken over by a subscription's node of the same name on another server
- **Clash conversion**: the groups of a subscription become policy groups, its rules become rule sets (one per target), its DNS settings DNS overrides; you tick what to take the first time (rules are off by default), and it follows every update. *Clash subscription content* in the group menu chooses again
- **Subscription DNS**: when a subscription names its provider's own DNS servers, the import offers them; they are used only for that subscription's nodes, without touching other subscriptions or the global DNS. Switch them per subscription in *Settings → DNS → Subscription DNS*
- **Import**: Ctrl+V, the Import button or a file dropped on the window; NextBox tells subscription links, node links, Clash / sing-box configs and NextBox backups apart, and names a subscription from its link or server (it asks only when neither has a name); when nodes are not imported, it lists which ones and why
- **Nodes**: edit common fields in a form or the full sing-box outbound JSON; list or grid view, right-click a node for its actions; drag to reorder, or sort by name, protocol, region, latency or download speed (a second click turns it around, a third turns it off); right-click a column header to choose the columns, where *No.*, *Port* and *Exit IP* show once ticked; Ctrl + click and Shift + click pick several nodes (Ctrl+A picks all while picking) to test, copy share links or delete; search, where `:443` finds nodes by port; remove duplicates; export share links; the traffic that went through a node shows after its name, direct traffic not counted
- **Flags and search by region**: a flag in front of every node, from the exit IP by default or the server IP; searching "Hong Kong" finds HK, 🇭🇰 and 香港
- **Chain proxies**: traffic through 2 to 8 nodes in turn, members from any group, the whole chain can be tested before saving
- **Switching without dropping**: the nodes of a group are loaded at once, so switching does not restart the core or break open connections
- **Latency tests**: one click tests the way the settings say, by URL (the default for new installs) or TCP; UDP protocols and chains always use the URL test. After testing a whole group the nodes go back to the order of the subscription, are sorted by latency or stay as they are, asked once on the first test and changed later in *Settings → Tests*
- **Info entries**: usage and expiry entries of a subscription are marked "Info"; they cannot be selected and are left out of tests
- **Unlock check**: whether a node can use Netflix, Disney+, YouTube Premium, ChatGPT, Gemini and TikTok; the results are kept on the node, and the home page shows those of the node in use
- **Download speed test**: downloads a test file through one node after another; the time and data per node can be set (10 s / 100 MB by default); the test file is chosen in *Settings → Tests*: Cloudflare, CacheFly or one of your own; a download the node throttles shows "Throttled", and the other file is tried. Latency and speed results are kept on the nodes and can be cleared from the test menu
- **Exit IP lookup**: *Look up exit IP* in the test menu finds the address a node uses to reach sites and shows it in the *Exit IP* column; *Settings → Tests → Exit IP* chooses auto, IPv4 only or IPv6 only
- **Front and landing proxies**: one node each, chosen in the settings of a group or a subscription; its nodes connect through the front node first and go out through the landing node

### Routing

- **Route modes**: global / rule / direct
- **Route path**: on the Routing page in the top bar. The order every connection is checked in as one line; ad blocking, scenes (AI services, streaming, game downloads direct, bypass mainland China), rules and rule sets can be dragged into order; steps that are off can be hidden
- **Routing schemes**: the route path can be kept as several schemes, switched on the route path card or in the tray menu; the rules a Clash subscription brings go into a scheme of their own
- **Tester**: type an address or IP and the path shows the step that catches it, and why
- **Rules**: by site category, domain, IP region, IP range or program, or in a text mode; rules can be named
- **Rule sets**: domains, IPs, programs, site categories, IP regions and online sing-box rule-sets or Clash rule providers (YAML / text) in one named set with one target; bulk paste
- **Right click on a connection**: add it to a rule set or make a new rule, by the site with its subdomains, the full name or the program; undo right away
- **Bypass mainland China**: built-in Chinese domain and IP rules, no download. Known foreign sites and sites on the mainland China list are not resolved; the rest are resolved with the remote DNS through the proxy (the default of a new install: never poisoned, and the direct DNS does not see the names), smartly (the direct DNS first, its answer kept when it is in mainland China, else the remote DNS through the proxy; installs from before 3.0.4 keep this one) or with the direct DNS
- **Policy groups**: group nodes by region, name keywords or by hand, use the fastest or a chosen one, and send different sites through different groups; you can also connect through a policy group (traffic is still counted per node), and an automatic group has its own test interval and is tested again right after a network change, WireGuard and WARP members included; a policy group card on the node page tests and sorts its own nodes by latency and download speed
- **Ad blocking**: in every route mode; the list can be the built-in one, anti-AD, AdRules, 217heidai (full or lite) or AWAvenue; the built-in list comes with the program, works on a first start without network and is still updated once connected; a third-party list downloads in the background after connecting and updates once a day
- **A single node**: rules, rule sets and route steps can send their traffic to one node, besides direct, proxy, block and the policy groups

### Connection and system

- **System proxy**: set on connect (also for PPPoE and VPN connections); put back to what it was before connecting on disconnect, quit or a core crash, and cleared at logoff or shutdown
- **TUN mode**: captures all traffic. The optional service mode needs administrator approval once, then TUN works without running NextBox elevated; *TUN exclusions* keep Tailscale, ZeroTier and similar networks out of TUN; optional FakeIP
- **DNS**: remote DNS through the proxy, direct DNS locally; UDP / TCP / DoT / DoQ / DoH / DoH3 (`h3://`). **DNS overrides** send chosen domains to another DNS server or give them fixed IPs; the **DNS query path** at the bottom of the page shows, in the order the core uses, which DNS answers which domains
- **Exit info**: the home page shows the exit IP (masked), region, network (ASN) and a status light; the check goes straight through the node in use, whatever the rules say; when the test URL does not open a fallback URL is tried: yellow means the node works but the test URL does not open, red that the node does not answer; a failure is retried after 3 seconds, then every 30 seconds
- **Home page**: its lower half shows the exit with its unlock results and how the traffic of this connection was routed (through the proxy or direct, and the routing steps used most); under *Quick settings* a *System proxy* switch sits below TUN mode, dimmed while TUN is on; when the log has warnings or errors, the log link says how many and opens the log at that level
- **Stall monitor**: when the connection is up but nothing gets through, it records what happened and finds the cause: node not responding, slow node, node connection lost, a short break, the local network, DNS, TUN / routing, or the core. With *Recover automatically* on, when only the old connections to the node turn out to be dead, the connections of the node in use are reset first, then all proxied ones if that does not help; direct connections are left alone. A record is kept even when the program exits during a stall. The switches and the records are in *Settings → Stalls & diagnostics*
- **Start with Windows**: shows whether it really works, with the reason and a fix when it does not; with service mode the service starts NextBox at logon
- **Tray**: stays in the tray when closed; the right-click menu connects and disconnects, switches the system proxy, TUN and the route mode, and picks a node per subscription (each with a latency test button) or a policy group; it follows the dark theme, and what it shows can be chosen in Settings; its node list can be folded, and you choose which groups it shows
- **Hotkeys**: system-wide keys for connect, system proxy, TUN, route mode, show window and latency test; none are set by default
- **Connections and logs**: live connections with the matched rule and exit node; log filter; a click selects a line, Ctrl + click adds one, Shift + click takes a range, Ctrl+C copies the selected lines and Ctrl+A selects all (the list does not scroll by itself while lines are selected); a right click copies the line, the domain / address in it, the selected lines or all lines shown; optional log files

### Data and look

- **Backups and encryption**: export / import nodes and subscriptions, routing rules, appearance and other settings (each optional), AES-256 with a password, the same format as Android; an import that fails leaves the nodes and settings as they were; nodes and subscriptions can also be stored encrypted
- **Updates**: a new version is looked for once a day (on by default; it can be turned off), or check by hand in *Settings → About*. A new version is downloaded after you agree (through the proxy while connected), with progress and cancel; it is checked, NextBox restarts to replace its files, and the service is updated too when installed; when the window of the new version does not come up, the old version is put back automatically
- **Appearance**: light / dark / system, adjustable levels, custom accent colour; one- or two-colour themes; a Mica background on Windows 11; Noto Sans SC
- **Settings search**: top left of the settings page (Ctrl+F)
- **Languages**: Simplified Chinese, Traditional Chinese, English

## The core

`core/NextBoxCore.exe` is built from the source of [NextBox-core](https://github.com/Efah-Dev/NextBox-core), a modified sing-box: the configuration
format is sing-box's, with only the protocols and options NextBox needs added. It is not affiliated with the sing-box project.

| | |
|---|---|
| Version | **NextBox-core 1.0.6**, based on sing-box 1.15.0-beta.7 |
| Build tags | `with_quic, with_dhcp, with_wireguard, with_utls, with_clash_api, with_naive_outbound, with_openvpn, with_purego, badlinkname, tfogo_checklinkname0` |

What it adds to sing-box (VLESS encryption, XHTTP, mieru, Juicity, TrustTunnel, WARP over MASQUE, AmneziaWG, and two DNS options), and how far each
is verified, is in [NextBox-core's README](https://github.com/Efah-Dev/NextBox-core/blob/main/README_EN.md). `libcronet.dll` is the network library NaiveProxy needs, and `wintun.dll` the driver library TUN mode needs.

The configuration NextBox writes uses options of NextBox-core: the core in `core/` cannot be replaced by the official sing-box.

## Where data is kept

Everything sits next to `NextBox.exe` (portable); copy the folder to move it:

| Path | Contents |
|---|---|
| `config/profiles.json` | Groups, subscriptions, nodes and policy groups (optionally encrypted) |
| `config/settings.json` | Settings |
| `config/rule-set/` | Rule-sets |
| `config/logs/` | Log files (with *Log to file* on) |
| `config/autostart.json` | Records of starts by Windows |
| `config/android.json` | Phone-only settings from an Android backup, exported again |
| `C:\Program Files\NextBox Service\` | Only with service mode; removed with the service |

Encrypted "with the Windows account", `profiles.json` opens only in this account on this PC: export a backup in *Settings → Backup & security* before moving.

## FAQ

**TUN mode does not start?** It needs administrator rights: install service mode in *Settings → TUN mode* (approve once), or *Restart as administrator*.

**Does the service need updating after updating NextBox?** Yes. *Settings → TUN mode* shows *Update service* when the versions differ. Connecting in TUN mode updates it as well, with one administrator prompt.

**A Chinese site still goes through the proxy with the bypass on?** Sites on the mainland China list go direct; others are resolved first and judged by the region of their IP.
A new install resolves names through the proxy, so a Chinese site that is not on the list may get an address abroad: choose "smart resolve" (the direct DNS first, so Chinese sites get the address nearest to you), or add a "domain → direct" rule for it.

**What is subscription DNS?** Some providers name their own DNS servers in Clash or sing-box subscriptions. NextBox offers them on import (ticked by default);
while one of that subscription's nodes is connected they replace the remote DNS, and they look up its nodes' addresses. Other subscriptions are not affected. *Settings → DNS* switches it off or sets it by hand.

**DNS overrides or subscription DNS?** DNS overrides work by domain (say, streaming sites through an unlocking DNS, or `nas.home.arpa` at a fixed IP) whatever node is connected;
subscription DNS works by subscription, only while one of its nodes is connected.

**Do the rules of a Clash subscription replace mine?** No. They are not imported by default; when ticked they become rule sets after your own rules, and updates replace only those.

**Which rule-set addresses work?** sing-box `.srs` / `.json` rule-sets and Clash rule providers (a YAML payload or a plain list). The binary Clash `mrs` format does not.

**Does switching nodes drop connections?** Nodes of one group (up to 200) are loaded together: new connections use the new node, open ones finish on the old one.
Switching to another group, editing a node or changing settings such as the route mode restarts the core. When a node the connection uses is edited, deleted or changed by a subscription update, NextBox reconnects by itself.

**Does a subscription update undo my order?** No. Your order stays, new nodes go to the end, nodes the subscription dropped are removed.

**How are flags decided?** *Settings → Tests → Node location*: the exit IP (one request to Cloudflare through the node during a URL test, most accurate) or the server IP (a local IP database).

**How do I send different sites through different nodes?** Make a policy group under *Policy groups* on the left of the Nodes page (say "Japan", fastest), then add a rule on the Routing page, such as "site category YouTube → Japan".

**How do I change the order of rules?** In the route path on the Routing page, drag the handle left of each step. The first step (LAN) and the last (everything else) stay in place; in rule mode the last one can go direct or to a policy group, for example to send only Google through a node and everything else direct.

**Do backups work on the phone?** Yes, in both directions; from the other system only settings that mean the same are taken, ports and TUN stay as they are.

**Start with Windows does not work?** *Settings → General → Start with Windows* shows the check and the reason, with a fix. "Did not start" usually means a security tool's startup manager blocked it.

**Tailscale / ZeroTier devices unreachable in TUN mode?** Add their ranges in *Settings → TUN mode → TUN exclusions* (Tailscale: `100.64.0.0/10`) or *Add from adapter*.

**Nodes skipped on import?** The message and the log say why.

**Port 2030 is taken?** Change the *Mixed port* in *Settings → Ports & system proxy*.

## What each version added

- **3.1.1**: routing is a page of its own in the top bar and the settings are regrouped; AmneziaWG; new verdicts and *Recover automatically* in the stall monitor; Ctrl / Shift multi-select of nodes, the No., Port and Exit IP columns, exit IP lookup, search by port; selecting and copying log lines; a system proxy switch on the home page; a choice of test file; the ad list comes with the program; NextBox-core 1.0.6
- **3.1.0**: routing schemes, front and landing proxies, a DNS protocol picker, subscriptions updated at the same time, hiding server addresses, OpenVPN and WireGuard nodes of Clash subscriptions
- **3.0.0**: the interface rewritten in Qt 6, no WebView2 needed; the core is NextBox-core, adding VLESS encryption, XHTTP, mieru, Juicity, TrustTunnel and WARP over MASQUE; stall monitor, error codes and a diagnostics report, interface size, policy groups in an order of your own, node search by several terms, a backup remote DNS
- **2.7.0**: fixed nodes in policy groups, LAN sharing, WebDAV backups, daily local backups, outbound adapters for nodes, single services in scenes, the search and window size kept, sing-box 1.14.9
- **2.6.0**: smart resolve, the DNS query path, tests and sorting on policy group cards, copying logs, in-app updates, unlock check, WARP nodes, Snell, rules to a single node, ad-blocking lists, home page cards, node domain DNS, sing-box 1.14.7
- **2.5.0**: tray menu, hotkeys, drag-and-drop import, grid view, download speed test, connecting through a policy group, sing-box 1.14.5
- **2.4.0**: Clash conversion, subscription DNS, DNS overrides, rules from the connections page, sorting by latency after a test, updates keep the order, appearance in backups
- **2.3.0**: rule sets, service mode, matched rules on the connections page, picking programs, settings search
- **2.2.0**: service catalog, several site categories at once, removing duplicates, ASN of the exit IP
- **2.1.0**: NaiveProxy, route path, TUN exclusions
- **2.0.0**: policy groups, new routing rules, backups and encryption, FakeIP, autostart check
- **1.2.0**: chain proxies, drag to reorder, flags and search by region
- **1.1.0**: switching without dropping, automatic subscription updates, update check
