// NextBox UI (Qt Quick). The prototype runs on mock data; the core process
// and its pipe come with the next milestone.
//
//   --page home|nodes|route|connections|logs|settings   the page to open
//   --dark                                        dark theme
//   --size WxH                                    window size (the window's place is then neither restored nor kept)
//   --text qt|native|curve                        text rendering to compare
//   --mica                                        with --mock: Mica behind the window
//   --mock                                        no core process: made-up figures, to work on the interface alone
//   --ui-state <file>                             with --mock: keep the interface's own state (column widths, searches, notices read) in this file
//   --pipe <name>                                 the core's pipe (default: the current user's); none is started
//   --debug                                       open with the debug overlay
//   --offline                                     start disconnected
//   --probe <dir>                                 save screenshot.png and probe.txt there, then quit
//   --probe-act connect|test|mode-rule|ads        with --probe --live: do what that click would do, after a second
//   --probe-scroll                                with --probe: scroll the node list while measuring
//   --probe-hide                                  with --probe: hide to the tray, measure, show again
//   --probe-tray                                  with --probe: open the tray menu twice, save tray.png and the times

#include "appinfo.h"
#include "perfrecorder.h"

#include <QFileInfo>
#include <QSGRendererInterface>
#include <QSurfaceFormat>
#include <QIcon>
#include <windows.h>
#include "coreclient.h"
#include "trayicon.h"
#include "windowframe.h"
#include "windowplace.h"

#include <QDateTime>
#include <QDir>
#include <QFile>
#include <QFontDatabase>
#include <QGuiApplication>
#include <QElapsedTimer>
#include <QImage>
#include <QScreen>
#include <QLocalServer>
#include <QLocalSocket>
#include <QQmlApplicationEngine>
#include <QQmlContext>
#include <QQuickItem>
#include <QQuickStyle>
#include <QQuickWindow>
#include <QTextStream>
#include <QTimer>


using namespace Qt::StringLiterals;

static QString option(const QStringList &args, const QString &name, const QString &fallback = {})
{
    const int i = args.indexOf(name);
    return i >= 0 && i + 1 < args.size() ? args[i + 1] : fallback;
}

// At a scale that is not a whole number (125 %, 150 %, 175 %) a text placed on a whole logical pixel can
// lie exactly half way between two physical ones. Text is drawn from ready-made pictures of its glyphs,
// taken without smoothing; exactly half way, the graphics card's arithmetic decides which physical pixel a
// row or a column of the picture lands on, and on some cards neighbouring rows go different ways: a glyph
// comes out a pixel taller, with rows doubled or lost. It comes and goes with the layout and with how the
// renderer happens to group the text.
//
// So at such scales everything in a window is moved by 1/32 of a logical pixel, right and down: nothing
// that sits on whole or half logical pixels is then half way between physical ones any more (150 %:
// .0, .25, .5, .75 become .05, .30, .55, .80), and the card has only one way to go. Graphics cards place
// things to 1/256 of a pixel, so the move is well above what they can tell apart, and small enough for
// pictures and edges to look the same. At whole scales nothing is moved.
class HalfPixelGuard : public QObject
{
public:
    using QObject::QObject;

    static void apply(QQuickWindow *window)
    {
        QQuickItem *root = window->contentItem();
        if (!root)
            return;
        const qreal ratio = window->effectiveDevicePixelRatio();
        const qreal nudge = qAbs(ratio - qRound(ratio)) < 0.01 ? 0.0 : 1.0 / 32;
        if (root->x() != nudge || root->y() != nudge)
            root->setPosition(QPointF(nudge, nudge));
    }

protected:
    bool eventFilter(QObject *object, QEvent *event) override
    {
        switch (event->type()) {
        case QEvent::Show:
        case QEvent::Expose:
        case QEvent::DevicePixelRatioChange:
            if (auto *window = qobject_cast<QQuickWindow *>(object))
                apply(window);
            break;
        default:
            break;
        }
        return false;
    }
};

// ---- a note of a crash of the interface, for the report the next start shows
// (config\crash\ui.log in NextBox's folder; AppInfo.takeCrash reads it). Written
// with the Windows API alone: after a crash little else can be relied on.
static wchar_t crashNotePath[1024];
static void writeCrashNote(const char *text)
{
    if (!crashNotePath[0])
        return;
    HANDLE h = CreateFileW(crashNotePath, FILE_APPEND_DATA, FILE_SHARE_READ, nullptr, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (h == INVALID_HANDLE_VALUE)
        return;
    DWORD n = 0;
    WriteFile(h, text, DWORD(strlen(text)), &n, nullptr);
    CloseHandle(h);
}
static LONG WINAPI onUnhandledException(EXCEPTION_POINTERS *e)
{
    void *at = e->ExceptionRecord->ExceptionAddress;
    HMODULE mod = nullptr;
    char name[MAX_PATH] = "?";
    if (GetModuleHandleExA(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, LPCSTR(at), &mod) && mod)
        GetModuleFileNameA(mod, name, sizeof name);
    const char *base = strrchr(name, '\\');
    char line[512];
    snprintf(line, sizeof line, "NextBox " NEXTBOX_VERSION " interface\r\nexception 0x%08lX at %s+0x%llX\r\n",
             e->ExceptionRecord->ExceptionCode, base ? base + 1 : name, (unsigned long long)((char *)at - (char *)mod));
    writeCrashNote(line);
    return EXCEPTION_EXECUTE_HANDLER;
}
static QtMessageHandler earlierMessageHandler = nullptr;
static void onQtMessage(QtMsgType type, const QMessageLogContext &context, const QString &message)
{
    if (type == QtFatalMsg)
        writeCrashNote(("NextBox " NEXTBOX_VERSION " interface\r\nfatal: " + message.toUtf8() + "\r\n").constData());
    if (earlierMessageHandler)
        earlierMessageHandler(type, context, message);
}
// Only in an installed NextBox (its config folder is beside runtime\): not in a development build.
static void armCrashNote()
{
    const QDir config(QDir(QCoreApplication::applicationDirPath()).absoluteFilePath(u"../config"_s));
    if (!config.exists())
        return;
    config.mkpath(u"crash"_s);
    const QString path = QDir::toNativeSeparators(QDir::cleanPath(config.absoluteFilePath(u"crash/ui.log"_s)));
    if (path.size() >= 1000)
        return;
    crashNotePath[path.toWCharArray(crashNotePath)] = 0;
    AppInfo::setCrashFile(path);
    SetUnhandledExceptionFilter(onUnhandledException);
    earlierMessageHandler = qInstallMessageHandler(onQtMessage);
}

int main(int argc, char *argv[])
{

    const qint64 started = QDateTime::currentMSecsSinceEpoch();
    // Animations advance by the time that has really passed. Qt's default
    // driver steps by the refresh interval it assumes for the screen, which
    // makes every animation run at the wrong speed when that guess is off
    // (several screens with different rates, variable refresh).
    // What the user chose to try (设置 → 诊断 → 渲染实验), read before anything of
    // Qt is set up. This program is in NextBox's runtime folder.
    wchar_t self[32768];
    const DWORD selfLen = GetModuleFileNameW(nullptr, self, 32768);
    QDir installPath(QFileInfo(QString::fromWCharArray(self, int(selfLen))).absolutePath());
    installPath.cdUp();
    const QString installRoot = installPath.absolutePath();
    const QVariantMap chosen = PerfRecorder::loadOptions(installRoot);
    auto choice = [&chosen](const char *key) { return chosen.value(QLatin1String(key)).toString(); };
    QVariantMap active;

    active.insert(u"animation"_s, choice("animation") == u"vsync" ? u"vsync"_s : u"elapsed"_s);
    if (choice("animation") != u"vsync" && !qEnvironmentVariableIsSet("QSG_USE_SIMPLE_ANIMATION_DRIVER"))
        qputenv("QSG_USE_SIMPLE_ANIMATION_DRIVER", "1");
    if (!choice("renderLoop").isEmpty())
        qputenv("QSG_RENDER_LOOP", choice("renderLoop").toLatin1());
    active.insert(u"renderLoop"_s, qEnvironmentVariable("QSG_RENDER_LOOP", u"threaded"_s));
    if (choice("backend") == u"d3d12") QQuickWindow::setGraphicsApi(QSGRendererInterface::Direct3D12);
    else if (choice("backend") == u"vulkan") QQuickWindow::setGraphicsApi(QSGRendererInterface::Vulkan);
    else if (choice("backend") == u"opengl") QQuickWindow::setGraphicsApi(QSGRendererInterface::OpenGL);
    else QQuickWindow::setGraphicsApi(QSGRendererInterface::Direct3D11);
    active.insert(u"backend"_s, choice("backend").isEmpty() ? u"d3d11"_s : choice("backend"));
    if (choice("vsync") == u"off") {
        QSurfaceFormat format = QSurfaceFormat::defaultFormat();
        format.setSwapInterval(0);
        QSurfaceFormat::setDefaultFormat(format);
    }
    active.insert(u"vsync"_s, choice("vsync") == u"off" ? u"off"_s : u"on"_s);
    // The scene graph's texture atlas is 2048x2048 by default, far more than
    // the few glyphs and marks of this interface need: 512 saves about 8 MB
    // with native text and about 28 MB with Qt's own text rendering.
    if (!qEnvironmentVariableIsSet("QSG_ATLAS_WIDTH")) {
        qputenv("QSG_ATLAS_WIDTH", "512");
        qputenv("QSG_ATLAS_HEIGHT", "512");
    }
    // (3.1.1) The JavaScript engine collects its garbage in one piece, as Qt did
    // before 6.8, not a step at a time. With 分流 as a page of its own, made in the
    // background like the other pages, a run of the probes now and then ended in a
    // crash (9 of 239, when something else was made in the same moment): the
    // engine had thrown away the properties and functions of objects of the page
    // still being made ("Cannot find member data", "… is not a function"), which
    // is what a collection in steps can do to objects made between two of its
    // steps. In one piece there is no "between": 200 runs, no crash. The price is
    // a pause of up to about 10 ms when it runs, a few times while starting.
    if (!qEnvironmentVariableIsSet("QV4_GC_TIMELIMIT"))
        qputenv("QV4_GC_TIMELIMIT", "0");
    // 界面大小 (设置 → 外观): everything larger or smaller, on top of Windows' own
    // scaling. Qt takes it when it starts, so it is read here, before that.
    int scaleAsked = 0;
    for (int i = 1; i + 1 < argc; ++i)
        if (qstrcmp(argv[i], "--scale") == 0)
            scaleAsked = atoi(argv[i + 1]);
    const int scaleLargest = AppInfo::scaleMax();
    const int uiScale = AppInfo::scaleFor(installRoot, scaleAsked);
    // An interface that opens another one (a change of size) hands its environment on,
    // and with it the size it set for itself: that one is taken back first. A factor
    // somebody set from outside is left alone.
    if (qEnvironmentVariableIsSet("NEXTBOX_SCALE")) {
        qunsetenv("QT_SCALE_FACTOR");
        qunsetenv("NEXTBOX_SCALE");
    }
    if (uiScale != 100 && !qEnvironmentVariableIsSet("QT_SCALE_FACTOR")) {
        qputenv("QT_SCALE_FACTOR", QByteArray::number(uiScale / 100.0, 'f', 2));
        qputenv("NEXTBOX_SCALE", "1");
    }
    QGuiApplication app(argc, argv);
    armCrashNote();
    app.setWindowIcon(QIcon(QStringLiteral(":/qt/qml/NextBox/assets/icon.ico")));
    app.setApplicationName(u"NextBox"_s);
    app.setOrganizationName(u"NextBox"_s);
    const QStringList args = app.arguments();

    // One window per user: a second start shows the first and leaves. (Not for
    // the probes, --mock or --pipe, which are for development.)
    const bool single = !args.contains(u"--mock"_s) && !args.contains(u"--probe"_s) && !args.contains(u"--pipe"_s);
    // --after <pid>: this one was started by an interface that is closing (to open at
    // another size): it waits until that one is gone, which else would be "the first"
    if (const DWORD before = option(args, u"--after"_s).toULong()) {
        if (HANDLE h = OpenProcess(SYNCHRONIZE, FALSE, before)) {
            WaitForSingleObject(h, 8000);
            CloseHandle(h);
        }
    }
    const QString lockName = u"NextBoxInterface-"_s + qEnvironmentVariable("USERNAME");
    QLocalServer lock;
    if (single) {
        QLocalSocket other;
        other.connectToServer(lockName);
        if (other.waitForConnected(300)) {
            other.write("show\n");
            other.waitForBytesWritten(500);
            return 0;
        }
        lock.listen(lockName);
    }

    // a see-through window, for Mica behind it (设置 → 外观); it costs nothing while the window paints itself opaque
    if (choice("alpha") != u"off")
        QQuickWindow::setDefaultAlphaBuffer(true);
    active.insert(u"alpha"_s, choice("alpha") == u"off" ? u"off"_s : u"on"_s);
    QQuickStyle::setStyle(u"Basic"_s);

    // The system's text rendering (DirectWrite) is the default: it is what the
    // web view of NextBox 2 drew with, it looks the same on every graphics
    // card and at every scale, and it needs no glyph textures of its own
    // (Qt's rendering kept 100 to 200 MB of them for Chinese, or chipped the
    // corners of the strokes when they were made small enough to afford).
    const QString text = option(args, u"--text"_s, choice("text").isEmpty() ? u"native"_s : choice("text"));
    active.insert(u"text"_s, text);
    PerfRecorder::instance()->setEnvironment(installRoot, active);
    if (text == u"native")
        QQuickWindow::setTextRenderType(QQuickWindow::NativeTextRendering);
    else if (text == u"curve")
        QQuickWindow::setTextRenderType(QQuickWindow::CurveTextRendering);
    else
        QQuickWindow::setTextRenderType(QQuickWindow::QtTextRendering);

    // --font: another family, to measure what the text font costs
    const QString family = option(args, u"--font"_s, u"Noto Sans SC"_s);
    // Windows 11 has Noto Sans SC; where it is missing (Windows 10), the copy
    // that comes with NextBox is used, so that the text looks the same everywhere.
    if (!QFontDatabase::hasFamily(family)) {
        const QString own = QCoreApplication::applicationDirPath() + u"/fonts/NotoSansSC-VF.ttf"_s;
        if (QFile::exists(own))
            QFontDatabase::addApplicationFont(own);
    }
    QFont font(family);
    font.setPixelSize(13);
    font.setWeight(QFont::Medium);
    // the variable font takes its weight as an axis value (see NextboxText.qml)
    const double weightScale = qEnvironmentVariableIsSet("NEXTBOX_WEIGHT_SCALE") ? qEnvironmentVariable("NEXTBOX_WEIGHT_SCALE").toDouble() : 1.0;
    font.setVariableAxis(QFont::Tag("wght"), float(500 * 0.97 * weightScale)); // dark text: see NextboxText.qml
    font.setHintingPreference(QFont::PreferNoHinting);
    app.setFont(font);

    // the first monospace family this machine has
    QString mono = u"Consolas"_s;
    for (const QString &family : {u"JetBrains Mono"_s, u"Cascadia Mono"_s, u"Consolas"_s}) {
        if (QFontDatabase::hasFamily(family)) {
            mono = family;
            break;
        }
    }

    auto *info = AppInfo::instance();
    info->setMonoFamily(mono);
    info->setWeightScale(weightScale);
    // the probes measure the interface alone
    const bool mock = args.contains(u"--mock"_s) || (args.contains(u"--probe"_s) && !args.contains(u"--live"_s));
    info->setMock(mock);
    info->setUiScale(installRoot, uiScale, scaleLargest);
    if (!mock) {
        const QString pipe = option(args, u"--pipe"_s);
        // this program is in NextBox's runtime folder: the core is beside the folder
        QDir up(app.applicationDirPath());
        up.cdUp();
        const QString installDir = up.absolutePath();
        // started by the updater: the core records that the new version is up
        QStringList forward;
        for (const QString &arg : args)
            if (arg.startsWith(u"--updated="_s) || arg == u"--update-failed"_s)
                forward << arg;
        CoreClient::instance()->setCoreArgs(forward);
        CoreClient::instance()->start(pipe, pipe.isEmpty() ? installDir + u"/NextBox.exe"_s : QString());
    }
    info->setUiFamily(family);
    info->setTextRendering(text);

    QQmlApplicationEngine engine;
    // The window opens where it was and as large as it was (WindowPlace); the first
    // time, 1080 x 680 where Windows puts it. Not for the probes, which photograph
    // one size, and not with --size.
    QSize size(1080, 680);
    bool sizeAsked = false;
    if (const QStringList wh = option(args, u"--size"_s).split(u'x'); wh.size() == 2) {
        size = QSize(wh[0].toInt(), wh[1].toInt());
        sizeAsked = true;
    }
    const bool keepPlace = !sizeAsked && !args.contains(u"--probe"_s);
    WindowPlace::Start place;
    if (keepPlace)
        place = WindowPlace::read(installRoot, QSize(0, 0));
    QVariantMap initial{
        {u"startPage"_s, option(args, u"--page"_s, u"home"_s)},
        {u"startSection"_s, option(args, u"--section"_s)},
        {u"startDark"_s, args.contains(u"--dark"_s)},
        {u"startDebug"_s, args.contains(u"--debug"_s)},
        {u"startOffline"_s, args.contains(u"--offline"_s)},
        {u"width"_s, place.known ? place.geometry.width() : size.width()},
        {u"height"_s, place.known ? place.geometry.height() : size.height()},
        {u"startMaximized"_s, place.known && place.maximized},
    };
    if (place.known) {
        initial.insert(u"x"_s, place.geometry.x());
        initial.insert(u"y"_s, place.geometry.y());
    }
    engine.setInitialProperties(initial);
    app.installEventFilter(new HalfPixelGuard(&app));
    QObject::connect(&engine, &QQmlApplicationEngine::objectCreationFailed, &app, [] { writeCrashNote("the interface could not be loaded\r\n"); QCoreApplication::exit(1); },
                     Qt::QueuedConnection);
    engine.loadFromModule("NextBox", "Main");
    if (engine.rootObjects().isEmpty())
        return 1;

    auto *window = qobject_cast<QQuickWindow *>(engine.rootObjects().constFirst());
    info->attach(window, started);
    if (keepPlace) {
        // (the smallest the window may be is Main.qml's to say: known only now)
        if (place.known) {
            const WindowPlace::Start fitted = WindowPlace::read(installRoot, window->minimumSize());
            if (fitted.known && fitted.geometry != place.geometry)
                window->setGeometry(fitted.geometry);
        }
        WindowPlace::instance()->attach(window, installRoot, place);
    }

    // The scene graph stays when the window hides: letting it go and making it
    // again lost the icons of the title bar and the weight of the text. Hidden
    // to the tray, the pages are let go instead (PageStack).
    WindowFrame::instance()->attach(window);
    PerfRecorder::instance()->attach(window);
    if (mock)
        TrayIcon::instance()->attach(window);
    QObject::connect(&lock, &QLocalServer::newConnection, window, [&lock, window] {
        if (auto *c = lock.nextPendingConnection())
            c->deleteLater();
        QMetaObject::invokeMethod(window, "fromTray");
    });
    QObject::connect(&app, &QCoreApplication::aboutToQuit, TrayIcon::instance(), &TrayIcon::remove);

    // --mock --act <what>: the sample interface stays open in the state a probe
    // would only photograph, to be tried by hand (a message to click, a dialog)
    if (const QString act = option(args, u"--act"_s); mock && !act.isEmpty() && !args.contains(u"--probe"_s))
        QTimer::singleShot(1200, window, [window, act] { QMetaObject::invokeMethod(window, "probeAct", Q_ARG(QVariant, act)); });

    if (const QString dir = option(args, u"--probe"_s); !dir.isEmpty()) {
        QDir().mkpath(dir);
        info->setSampling(true);
        info->setProbing(true);
        const bool scroll = args.contains(u"--probe-scroll"_s);
        // --probe-steady: the figures cover only what comes after the start
        if (args.contains(u"--probe-steady"_s))
            QTimer::singleShot(900, info, [info] { info->resetFrames(); });
        const bool longer = scroll || args.contains(u"--probe-act"_s) || args.contains(u"--probe-tray-hold"_s);
        if (const QString act = option(args, u"--probe-act"_s); !act.isEmpty())
            QTimer::singleShot(1000, window, [window, act] { QMetaObject::invokeMethod(window, "probeAct", Q_ARG(QVariant, act)); });
        if (scroll)
            QTimer::singleShot(900, window, [window] { QMetaObject::invokeMethod(window, "probeScroll"); });
        if (args.contains(u"--probe-hide"_s)) {
            auto lines = std::make_shared<QStringList>();
            auto mem = [=](const char *what) {
                lines->append(QStringLiteral("%1 private %2 MB, working set %3 MB").arg(QLatin1String(what)).arg(info->privateMb(), 0, 'f', 1).arg(info->workingSetMb(), 0, 'f', 1));
            };
            auto shownAt = std::make_shared<qint64>(0);
            QTimer::singleShot(2200, window, [=] { mem("shown:"); QMetaObject::invokeMethod(window, "toTray"); });
            QTimer::singleShot(6400, window, [=] {
                mem("hidden for 4 s:");
                *shownAt = QDateTime::currentMSecsSinceEpoch();
                QObject::connect(window, &QQuickWindow::frameSwapped, window, [=] {
                    if (*shownAt) {
                        lines->append(QStringLiteral("shown again: first frame after %1 ms").arg(QDateTime::currentMSecsSinceEpoch() - *shownAt));
                        *shownAt = 0;
                    }
                });
                QMetaObject::invokeMethod(window, "fromTray");
            });
            QTimer::singleShot(8600, window, [=] {
                mem("shown again:");
                QFile f(dir + u"/hide.txt"_s);
                if (f.open(QIODevice::WriteOnly | QIODevice::Text))
                    QTextStream(&f) << lines->join(u'\n') << '\n';
                window->grabWindow().save(dir + u"/screenshot.png"_s);
                QCoreApplication::exit(0);
            });
            return app.exec();
        }
        // Mica switched on and off (--probe-act mica): the colour of a piece of the
        // window's background on the screen, every few milliseconds. A flash shows
        // as a value outside the range between the two states.
        if (option(args, u"--probe-act"_s) == u"mica"_s) {
            auto lines = std::make_shared<QStringList>();
            auto clock = std::make_shared<QElapsedTimer>();
            auto *watch = new QTimer(window);
            watch->setInterval(8);
            QObject::connect(watch, &QTimer::timeout, window, [=] {
                const QPoint at = window->mapToGlobal(QPoint(int(window->width() * 0.5), int(window->height() - 6)));
                const QImage shot = window->screen()->grabWindow(0, at.x(), at.y(), 12, 4).toImage();
                long r = 0, g = 0, b = 0;
                for (int y = 0; y < shot.height(); ++y)
                    for (int x = 0; x < shot.width(); ++x) {
                        const QRgb p = shot.pixel(x, y);
                        r += qRed(p); g += qGreen(p); b += qBlue(p);
                    }
                const int n = qMax(1, shot.width() * shot.height());
                lines->append(QStringLiteral("%1 ms  %2 %3 %4").arg(clock->elapsed()).arg(r / n).arg(g / n).arg(b / n));
            });
            QTimer::singleShot(600, window, [=] { clock->start(); watch->start(); });
            // what the screen shows while Mica is on
            QTimer::singleShot(1750, window, [=] { QGuiApplication::primaryScreen()->grabWindow(0).save(dir + u"/screen-on.png"_s); });
            QTimer::singleShot(3600, window, [=] {
                watch->stop();
                QFile f(dir + u"/mica.txt"_s);
                if (f.open(QIODevice::WriteOnly | QIODevice::Text))
                    QTextStream(&f) << lines->join(u'\n') << '\n';
                QGuiApplication::primaryScreen()->grabWindow(0).save(dir + u"/screen.png"_s);
            });
        }
        // stills of a transition (--probe-act film:<action>, run five times slower)
        if (option(args, u"--probe-act"_s).startsWith(u"film:"_s)) {
            for (int i = 0; i < 8; ++i)
                QTimer::singleShot(1000 + 60 + 240 * i, window, [=] { window->grabWindow().save(dir + QStringLiteral("/film%1.png").arg(i)); });
        }
        // the tray menu left open (--probe-tray-hold): is it still there after a click elsewhere?
        if (args.contains(u"--probe-tray-hold"_s)) {
            auto lines = std::make_shared<QStringList>();
            auto note = [=](const char *what) {
                QVariant shown;
                QMetaObject::invokeMethod(window, "trayShown", Q_RETURN_ARG(QVariant, shown));
                lines->append(QString::fromLatin1(what) + (shown.toBool() ? u" open"_s : u" closed"_s));
            };
            QTimer::singleShot(900, window, [=] { QMetaObject::invokeMethod(window, "openTray", Q_ARG(QVariant, -1), Q_ARG(QVariant, -1)); });
            QTimer::singleShot(1700, window, [=] { note("before the click:"); });
            QTimer::singleShot(3900, window, [=] {
                note("after the click:");
                QFile f(dir + u"/trayhold.txt"_s);
                if (f.open(QIODevice::WriteOnly | QIODevice::Text))
                    QTextStream(&f) << lines->join(u'\n') << '\n';
            });
        }
        // the tray menu: the first opening creates it, the second only shows it
        if (args.contains(u"--probe-tray"_s)) {
            auto times = std::make_shared<QStringList>();
            auto note = [=](const char *what) { times->append(QString::fromLatin1(what) + u" "_s + window->property("trayOpenMs").toString() + u" ms"_s); };
            QTimer::singleShot(900, window, [=] { QMetaObject::invokeMethod(window, "openTray", Q_ARG(QVariant, -1), Q_ARG(QVariant, -1)); });
            QTimer::singleShot(1500, window, [=] { note("tray menu, first opening:"); QMetaObject::invokeMethod(window, "probeTray", Q_ARG(QVariant, dir + u"/tray.png"_s)); });
            QTimer::singleShot(1700, window, [=] {
                QVariant place;
                QMetaObject::invokeMethod(window, "trayPlace", Q_RETURN_ARG(QVariant, place));
                times->append(u"tray menu at: "_s + place.toString());
                QGuiApplication::primaryScreen()->grabWindow(0).save(dir + u"/screen.png"_s);
            });
            QTimer::singleShot(1900, window, [=] { QMetaObject::invokeMethod(window, "openTray", Q_ARG(QVariant, -1), Q_ARG(QVariant, -1)); });
            QTimer::singleShot(2150, window, [=] { QMetaObject::invokeMethod(window, "openTray", Q_ARG(QVariant, -1), Q_ARG(QVariant, -1)); });
            QTimer::singleShot(2550, window, [=] {
                note("tray menu, opened again:");
                QFile f(dir + u"/tray.txt"_s);
                if (f.open(QIODevice::WriteOnly | QIODevice::Text))
                    QTextStream(&f) << times->join(u'\n') << '\n';
            });
        }
        QTimer::singleShot(longer ? 4200 : 2600, window, [=] {
            window->grabWindow().save(dir + u"/screenshot.png"_s);
            QFile f(dir + u"/probe.txt"_s);
            if (f.open(QIODevice::WriteOnly | QIODevice::Text))
                QTextStream(&f) << info->summary() << '\n';
            QCoreApplication::exit(0);
        });
    }

    return app.exec();
}
