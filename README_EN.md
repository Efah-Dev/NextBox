<p align="center">
  <img src="docs/logo.png" width="120" alt="NextBox logo">
</p>

<h1 align="center">NextBox 3.0 Beta</h1>

<p align="center">
  The next major version of NextBox for Windows: the interface rewritten in Qt 6
</p>

<p align="center">
  <img src="https://img.shields.io/badge/version-3.0.0--beta.1-f472b6" alt="Version">
  <img src="https://img.shields.io/badge/status-in%20testing%2C%20not%20released-f59e0b" alt="Status">
  <img src="https://img.shields.io/badge/Windows-10%20%2F%2011-0078D4" alt="Platform">
  <img src="https://img.shields.io/badge/Qt-6.12-41CD52" alt="Qt">
  <img src="https://img.shields.io/badge/sing--box-1.14.9-5B6678" alt="sing-box">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue" alt="License"></a>
</p>

<p align="center">
  <a href="README.md">简体中文</a> · <b>English</b> · <a href="https://github.com/Efah-Dev/NextBox">Stable version (main branch)</a> · <a href="https://nextbox.efah.dev/">Website</a> · <a href="https://t.me/nextboxofficial">Telegram channel</a>
</p>

> **This is the testing branch.** It holds the code of NextBox 3.0 as it is being developed; no package has been released from it.
> For everyday use, download the [stable version](https://github.com/Efah-Dev/NextBox/releases/latest). Its code and documentation are on the [main branch](https://github.com/Efah-Dev/NextBox).

<p align="center">
  <img src="docs/beta/home.png" width="49%" alt="Home">
  <img src="docs/beta/nodes.png" width="49%" alt="Nodes">
</p>
<p align="center">
  <img src="docs/beta/settings.png" width="49%" alt="Routing rules">
  <img src="docs/beta/dark.png" width="49%" alt="Dark theme">
</p>

<p align="center"><sub>The nodes, addresses and traffic in the screenshots are sample data.</sub></p>

## What is different from 2.7

The interface of 2.7 is Wails + Vue, running in WebView2. In 3.0 the interface is Qt 6 / QML and the program is two processes:

| | 2.7 (main branch) | 3.0 Beta (this branch) |
|---|---|---|
| Interface | Vue 3, drawn by WebView2 | Qt Quick (QML), drawn with Direct3D 11 |
| Processes | One program plus WebView2's processes | The core process `nextbox-core.exe` + the interface `NextBoxUi.exe` |
| Between the two | Wails bindings | JSON messages over a named pipe (`internal/ipc`) |
| Closed to the tray | The interface stays loaded | The interface process stays, its pages are unloaded and their memory given back |
| Needs | WebView2 Runtime | Nothing: the Qt libraries come with it |

It does what 2.7.1 does: home, nodes, connections, logs, the settings in sections, the tray menu, policy groups, chain proxies, the routing path with rule sets, DNS, backups (file / WebDAV / LAN), in-app updates, global hotkeys, diagnostics. Of the routing rules only the path view exists; the card view and the text mode of 2.7 were not carried over.

The Go code is shared with the main branch (subscriptions, config generation, running the core, service mode and so on). Besides the new interface, 3.0 adds:

- Error codes for a failed connection, each with what to do about it
- A diagnostics report that can be exported
- A clear glass material (can be turned off)

## Where it stands

- Every page passes the automated checks with sample data; the main pages were also checked against a real core.
- Not yet tried widely across graphics cards, scale factors and refresh rates: text rendering and the smoothness of animations may differ from one machine to another.
- The interface's font is Noto Sans SC: Windows 11 has it, elsewhere the copy that comes with the package is used.
- The Beta has a NextBox service of its own and can be installed beside the stable version. Its data is in the `config` folder next to the program, apart from the stable version's.

## Building from source

Needs [Go](https://go.dev/dl/) 1.25+, Qt 6.12 (MinGW 64-bit, with CMake and Ninja, installed in `C:\Qt` by default) and Git Bash. The scripts in `ui/tools` need [Node.js](https://nodejs.org/); they are only used when translations, icons or settings change.

```bash
git clone -b beta https://github.com/Efah-Dev/NextBox.git
cd NextBox
powershell -ExecutionPolicy Bypass -File scripts/build-core.ps1      # the sing-box core → build/bin/core, from the source in ../sing-box-stable
powershell -ExecutionPolicy Bypass -File scripts/build-service.ps1   # NextBoxService.exe for service mode
bash ui/build.sh                                                     # the interface → ui/build
bash ui/package.sh                                                   # core process + interface + Qt libraries → ui/dist, ready to run
go test ./...
```

The interface alone, without a core:

```bash
bash ui/run.sh --mock            # sample data
bash ui/run.sh --mock --dark --page nodes
```

<details>
<summary>Layout</summary>

```
cmd/nextbox-core/        The core process: everything the application does, offered to the interface over a named pipe
cmd/nextbox-ctl/         Calls the core process from the command line (for debugging)
cmd/genapi/              Generates ui/qml/Api.qml from the Go source
cmd/nextbox-service/     NextBoxService.exe (service mode)
internal/
  app/       The application; shell.go keeps the window implementation apart, core.go is the core process's side, errcode.go the error codes
  ipc/       The named pipe protocol: JSON messages, method dispatch, events
  diag/      The diagnostics report
  clash/ config/ store/ link/ sub/ core/ geo/ vault/ service/ sys/ …   as on the main branch
ui/
  app/       C++: start-up, the connection to the core, the window frame and Mica, the tray icon, the node list model
  launcher/  NextBox.exe: the small program that starts the core process
  qml/       The interface: controls/, shell/ (title bar, tray menu, dialogs), pages/ (the pages and the settings sections)
  i18n/      English and Traditional Chinese for the interface's texts
  tools/     Scripts that generate the translation table, the settings search index, icons and flags
  build.sh package.sh run.sh
frontend/                The Vue interface of 2.7, kept for reference and as the source of the translations
```

</details>

## Credits

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray): the project NextBox comes from
- [SagerNet/sing-box](https://github.com/SagerNet/sing-box): the proxy core
- [Qt](https://www.qt.io/): the interface framework (LGPL-3.0, linked dynamically)
- [go-winio](https://github.com/microsoft/go-winio), [Twemoji](https://github.com/twitter/twemoji) (flag artwork)
- Developed with the help of Claude (Anthropic)

The licenses of the components are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## License

[GPL-3.0-or-later](LICENSE). Use it within the laws of your country or region.
