<p align="center">
  <img src="docs/logo.png" width="120" alt="NextBox logo">
</p>

<h1 align="center">NextBox 3.0 Beta</h1>

<p align="center">
  NextBox for Windows 的下一个大版本：界面用 Qt 6 重写
</p>

<p align="center">
  <img src="https://img.shields.io/badge/版本-3.0.0--beta.1-f472b6" alt="Version">
  <img src="https://img.shields.io/badge/状态-测试中，尚未发布-f59e0b" alt="Status">
  <img src="https://img.shields.io/badge/Windows-10%20%2F%2011-0078D4" alt="Platform">
  <img src="https://img.shields.io/badge/Qt-6.12-41CD52" alt="Qt">
  <img src="https://img.shields.io/badge/sing--box-1.14.9-5B6678" alt="sing-box">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue" alt="License"></a>
</p>

<p align="center">
  <b>简体中文</b> · <a href="README_EN.md">English</a> · <a href="https://github.com/Efah-Dev/NextBox">正式版（main 分支）</a> · <a href="https://nextbox.efah.dev/">官网</a> · <a href="https://t.me/nextboxofficial">Telegram 频道</a>
</p>

> **这是测试分支。** 这里是 NextBox 3.0 的开发代码，还没有发布安装包。
> 日常使用请下载[正式版](https://github.com/Efah-Dev/NextBox/releases/latest)，它的代码和说明在 [main 分支](https://github.com/Efah-Dev/NextBox)。

<p align="center">
  <img src="docs/beta/home.png" width="49%" alt="启动页">
  <img src="docs/beta/nodes.png" width="49%" alt="节点页">
</p>
<p align="center">
  <img src="docs/beta/settings.png" width="49%" alt="分流规则">
  <img src="docs/beta/dark.png" width="49%" alt="深色主题">
</p>

<p align="center"><sub>截图中的节点、地址和流量均为示例数据。</sub></p>

## 与 2.7 的区别

2.7 的界面是 Wails + Vue，运行在 WebView2 里。3.0 把界面换成了 Qt 6 / QML，程序拆成两个进程：

| | 2.7（main 分支） | 3.0 Beta（本分支） |
|---|---|---|
| 界面 | Vue 3，WebView2 渲染 | Qt Quick（QML），Direct3D 11 渲染 |
| 进程 | 一个程序加 WebView2 的多个进程 | 内核进程 `nextbox-core.exe` + 界面进程 `NextBoxUi.exe` |
| 界面与功能的连接 | Wails 绑定 | 命名管道上的 JSON 消息（`internal/ipc`） |
| 关闭到托盘 | 界面常驻 | 界面进程保留，页面全部卸载并交还内存 |
| 运行环境 | 需要 WebView2 Runtime | 自带 Qt 运行库，不依赖 WebView2 |

功能与 2.7.1 对齐：启动、节点、连接、日志、分区设置、托盘菜单、分组代理、链式代理、路由路径与规则集、DNS、备份（文件 / WebDAV / 局域网）、应用内更新、全局快捷键、诊断。分流规则只保留「路由路径」一种视图，2.7 的卡片视图和文本模式没有移植。

Go 部分与 main 分支共用同一套代码（订阅解析、配置生成、内核管理、服务模式等）。除界面重写外，3.0 新增：

- 连接失败的错误码与对应的处理建议
- 诊断报告导出
- 透明玻璃材质（可关闭）

## 目前状态

- 全部页面在示例数据下通过了自动检查；接入真实内核的检查覆盖了主要页面。
- 尚未在多种显卡、缩放比例和刷新率下充分验证，文字渲染和动画流畅度可能因设备而异。
- 界面字体为 Noto Sans SC：Windows 11 自带，其他系统使用安装包里附带的一份。
- 测试版使用独立的 NextBox 服务，可与正式版同时安装；数据保存在程序目录下的 `config` 文件夹，与正式版互不影响。

## 从源码编译

需要 [Go](https://go.dev/dl/) 1.25+、Qt 6.12（MinGW 64-bit，含 CMake 与 Ninja，默认安装在 `C:\Qt`）和 Git Bash。`ui/tools` 下的脚本需要 [Node.js](https://nodejs.org/)，只在修改翻译、图标或设置项时才用得到。

```bash
git clone -b beta https://github.com/Efah-Dev/NextBox.git
cd NextBox
powershell -ExecutionPolicy Bypass -File scripts/build-core.ps1      # sing-box 内核 → build/bin/core，读取 ../sing-box-stable 的源码
powershell -ExecutionPolicy Bypass -File scripts/build-service.ps1   # 服务模式用的 NextBoxService.exe
bash ui/build.sh                                                     # 界面 → ui/build
bash ui/package.sh                                                   # 内核进程 + 界面 + Qt 运行库 → ui/dist，可直接运行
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
cmd/nextbox-core/        内核进程：应用的全部功能，通过命名管道向界面提供接口
cmd/nextbox-ctl/         命令行调用内核进程接口（调试用）
cmd/genapi/              从 Go 源码生成 ui/qml/Api.qml
cmd/nextbox-service/     NextBoxService.exe（服务模式）
internal/
  app/       应用逻辑；shell.go 隔离窗口实现，core.go 是内核进程一侧，errcode.go 是错误码
  ipc/       命名管道协议：JSON 消息、方法分发、事件
  diag/      诊断报告
  clash/ config/ store/ link/ sub/ core/ geo/ vault/ service/ sys/ …   与 main 分支相同
ui/
  app/       C++：启动、内核连接、窗口边框与 Mica、托盘图标、节点列表模型
  launcher/  NextBox.exe：启动内核进程的小程序
  qml/       界面：controls/ 控件，shell/ 标题栏、托盘菜单和对话框，pages/ 各页面与设置分区
  i18n/      界面文字的英文与繁体中文
  tools/     生成翻译表、设置搜索索引、图标和旗帜的脚本
  build.sh package.sh run.sh
frontend/                2.7 的 Vue 界面，保留作对照，也是翻译文本的来源
```

</details>

## 致谢

- [MatsuriDayo/nekoray](https://github.com/MatsuriDayo/nekoray)：NextBox 的原项目
- [SagerNet/sing-box](https://github.com/SagerNet/sing-box)：代理内核
- [Qt](https://www.qt.io/)：界面框架（LGPL-3.0，动态链接）
- [go-winio](https://github.com/microsoft/go-winio)、[Twemoji](https://github.com/twitter/twemoji)（旗帜图形）
- 由 Claude（Anthropic）协助开发

各组件的许可证见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 许可证

[GPL-3.0-or-later](LICENSE)。请在遵守所在国家或地区法律法规的前提下使用。
