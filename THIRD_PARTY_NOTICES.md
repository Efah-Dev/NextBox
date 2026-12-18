# Third-Party Notices

NextBox is licensed under the GNU General Public License v3.0 or later (see `LICENSE`).
It includes or redistributes the following third-party software.

## Bundled in the release package

| Component | Version | License | Source |
|---|---|---|---|
| NextBox-core (proxy core, `core/NextBoxCore.exe`), a modified sing-box | 1.0.0, based on sing-box 1.15.0-beta.1 | GPL-3.0-or-later, with sing-box's additional naming clause (see below) | https://github.com/Efah-Dev/NextBox-core |
| sing-box, which NextBox-core is a modified version of | 1.15.0-beta.1 | GPL-3.0-or-later, with an additional naming clause (see below) | https://github.com/SagerNet/sing-box/tree/v1.15.0-beta.1 |
| VLESS encryption in NextBox-core (`common/vlessenc`), taken from Xray-core | 26.11.9 | MPL-2.0 | https://github.com/XTLS/Xray-core |
| mieru protocol in NextBox-core (the `mieru` outbound uses mieru's own code through its API for other programs) | 3.41.0 | GPL-3.0 | https://github.com/enfein/mieru |
| Juicity and TrustTunnel outbounds in NextBox-core (`protocol/juicity`, `protocol/trusttunnel`): NextBox-core's own code for the protocols of Juicity and of TrustTunnel, which it follows as of the versions named | Juicity 0.5.0, TrustTunnel 1.3.1 | GPL-3.0-or-later (as NextBox-core) | https://github.com/juicity/juicity, https://github.com/TrustTunnel/TrustTunnel |
| XHTTP transport in NextBox-core (`transport/v2rayxhttp`): NextBox-core's own code for the protocol of Xray-core, which it follows as of the version named | 26.11.9 | GPL-3.0-or-later (as NextBox-core) | https://github.com/XTLS/Xray-core |
| WARP over MASQUE in NextBox-core (`protocol/masque/cloudflare.go`) and its registration (`internal/warp/masque.go`): own code for how Cloudflare WARP speaks MASQUE, as known from the open client usque, which it follows as of the version named | usque, December 2026 | GPL-3.0-or-later (as NextBox-core) | https://github.com/Diniboy1123/usque |
| cronet-go library (`core/libcronet.dll`, used by the NaiveProxy outbound) | lib/windows_amd64 v0.0.0-20261126082848-2767273ce7ab (the version sing-box 1.15.0-beta.1 pins) | GPL-3.0-or-later; built from the Chromium network stack (BSD-3-Clause) | https://github.com/SagerNet/cronet-go |
| Noto Sans SC (UI font, embedded in `NextBox.exe`) | 5.3.1 (@fontsource-variable) | SIL Open Font License 1.1 | https://github.com/notofonts/noto-cjk |

`core/NextBoxCore.exe` is built by `scripts/build-core.ps1` from NextBox-core, a **modified version** of
sing-box v1.15.0-beta.1 (what is changed is listed in NextBox-core's README), with fewer build tags than the official sing-box release (only the features NextBox uses). Its complete corresponding source code is available
at the link above. Because it is modified, it does not carry sing-box's name. The sing-box license adds: *"no derivative work may use the name or imply
association with this application without prior consent."* NextBox is an independent project and is
**not affiliated with or endorsed by** SagerNet or the sing-box project.

`core/libcronet.dll` is copied unchanged from the cronet-go module that the sing-box source pins,
as the official sing-box Windows release does.

The full license texts are included in the release package under `licenses/`.

## Compiled into NextBox.exe

| Component | License |
|---|---|
| Wails v2 (`github.com/wailsapp/wails/v2`) | MIT |
| go-webview2 (`github.com/wailsapp/go-webview2`) | MIT |
| fyne systray (`fyne.io/systray` v1.12.2, modified: retries adding the tray icon, see `third_party/systray/NEXTBOX.md`) | Apache-2.0 |
| go-winio (`github.com/Microsoft/go-winio`, named pipes of service mode; also in `core/NextBoxService.exe`) | MIT |
| yaml.v3 (`gopkg.in/yaml.v3`) | MIT and Apache-2.0 |
| Gorilla WebSocket (`github.com/gorilla/websocket` v1.5.3, the gost-plugin relay) | BSD-2-Clause |
| smux (`github.com/xtaci/smux` v1.5.50, the gost-plugin relay) | MIT |
| Go extended libraries (`golang.org/x/sys`, `x/net`, `x/crypto`, `x/text`) | BSD-3-Clause |
| Vue 3 (`vue`) | MIT |
| maxminddb-golang (`github.com/oschwald/maxminddb-golang`) | ISC |
| country-flag-emoji-polyfill (font loading approach) | MIT |
| Twemoji Country Flags font (flag emoji, embedded) | CC-BY-4.0, artwork from Twemoji (https://github.com/twitter/twemoji) |
| Simple Icons (brand icons of the services, `frontend/src/serviceIcons.ts`) | CC0-1.0 (https://simpleicons.org); the brands belong to their owners |
| Other indirect Go modules (see `go.mod` / `go.sum`) | MIT / BSD / Apache-2.0 |

## The Qt interface (3.0 Beta)

The interface of the 3.0 Beta (`ui/`, packaged in `runtime/`) uses the following in addition.

| Component | License | How it is used |
|---|---|---|
| Qt 6.12.1, open-source edition: Core, Gui, Network, OpenGL, Qml, QmlModels, QmlMeta, QmlWorkerScript, Quick, Quick Controls 2, Quick Templates 2, Quick Shapes, Quick Effects, Svg, with the `windows` platform plugin and the image format and icon plugins | LGPL-3.0 | The unmodified libraries of the Qt Project's release, as separate DLLs in `runtime/`, linked dynamically: they can be replaced by another build of the same version. Source: https://code.qt.io and https://download.qt.io |
| GCC runtime from MinGW-w64 (`libstdc++-6.dll`, `libgcc_s_seh-1.dll`) | GPL-3.0-or-later with the GCC Runtime Library Exception | Unmodified, in `runtime/` |
| winpthreads (`libwinpthread-1.dll`) | MIT and BSD-3-Clause | Unmodified, in `runtime/` |
| Twemoji flag artwork (`ui/assets/flags/*.svg`, drawn from the colour layers of the Twemoji Country Flags font by `ui/tools/gen-flags.mjs`) | CC-BY-4.0, Copyright Twitter, Inc and other contributors | Compiled into `NextBoxUi.exe` |
| OpenCC conversion tables through opencc-js (the Traditional Chinese of the interface's texts is converted from the Simplified text when the translation table is built) | Apache-2.0 | Build time only; the converted texts are in `ui/i18n/strings.json` |
| Noto Sans SC (`runtime/fonts/NotoSansSC-VF.ttf`, the interface's font, loaded only where Windows does not have it) | SIL Open Font License 1.1 | Unmodified, as a file of its own |

## Rule-set data

| Data | License | Source |
|---|---|---|
| `geosite-cn.srs`, `geoip-cn.srs` (embedded in `NextBox.exe`, unmodified) | See the upstream repositories | `rule-set` branches of https://github.com/SagerNet/sing-geosite and https://github.com/SagerNet/sing-geoip |
| Other geosite / geoip rule-sets (downloaded on demand, not bundled) | See the upstream repositories | same as above |
| `geoip.db` (only when node location is set to *server IP*; downloaded on demand to `config/`, not bundled) | See the upstream repository | `release` branch of https://github.com/SagerNet/sing-geoip |

## Origin

NextBox is based on NekoBox for PC (nekoray, GPL-3.0) by MatsuriDayo:
https://github.com/MatsuriDayo/nekoray
