#include "appinfo.h"
#include "windowplace.h"
#include <QFile>

#include <QClipboard>
#include <QDateTime>
#include <QMutexLocker>
#include <QScreen>
#include <QGuiApplication>
#include <QPixmapCache>
#include <QQmlEngine>
#include <QQuickWindow>
#include <QSGRendererInterface>
#include <QTimer>
#include <QCoreApplication>
#include <QDir>
#include <QProcess>
#include <QSettings>
#include <algorithm>
#include <vector>

#include <windows.h>
#include <commdlg.h>
#include <psapi.h>
#include <string>

AppInfo *AppInfo::instance()
{
    static AppInfo *self = new AppInfo;
    return self;
}

AppInfo *AppInfo::create(QQmlEngine *, QJSEngine *)
{
    auto *self = instance();
    QJSEngine::setObjectOwnership(self, QJSEngine::CppOwnership);
    return self;
}

AppInfo::AppInfo(QObject *parent) : QObject(parent)
{
    m_clock.start();
    auto *timer = new QTimer(this);
    timer->setInterval(1000);
    connect(timer, &QTimer::timeout, this, &AppInfo::sample);
    timer->start();
}

QString AppInfo::version() const { return QStringLiteral(NEXTBOX_VERSION); }

static QString crashFile;
void AppInfo::setCrashFile(const QString &path) { crashFile = path; }
QString AppInfo::takeCrash()
{
    if (crashFile.isEmpty())
        return {};
    QFile f(crashFile);
    if (!f.open(QIODevice::ReadOnly))
        return {};
    const QString text = QString::fromUtf8(f.read(8000)).trimmed();
    f.close();
    f.remove();
    return text;
}
QString AppInfo::qtVersion() const { return QString::fromLatin1(qVersion()); }

void AppInfo::attach(QQuickWindow *window, qint64 processStartMs)
{
    m_window = window;
    m_processStart = processStartMs;
    // on the render thread, where the frame was presented: a queued call would
    // measure when the interface thread got round to it instead
    connect(window, &QQuickWindow::frameSwapped, this, &AppInfo::onFrame, Qt::DirectConnection);
    connect(window, &QQuickWindow::sceneGraphInitialized, this, [this] {
        switch (m_window->rendererInterface()->graphicsApi()) {
        case QSGRendererInterface::Direct3D11: m_api = QStringLiteral("Direct3D 11"); break;
        case QSGRendererInterface::Direct3D12: m_api = QStringLiteral("Direct3D 12"); break;
        case QSGRendererInterface::Vulkan: m_api = QStringLiteral("Vulkan"); break;
        case QSGRendererInterface::OpenGL: m_api = QStringLiteral("OpenGL"); break;
        case QSGRendererInterface::Software: m_api = QStringLiteral("Software"); break;
        default: m_api = QStringLiteral("Unknown"); break;
        }
    }, Qt::DirectConnection);
}

void AppInfo::onFrame()
{
    const qint64 now = m_clock.nsecsElapsed();
    QMutexLocker lock(&m_frameMutex);
    if (m_firstFrame < 0)
        m_firstFrame = int(QDateTime::currentMSecsSinceEpoch() - m_processStart);
    ++m_framesThisSecond;
    // A gap longer than a quarter second is the scene standing still, not a slow frame.
    if (m_sampling && m_last && now - m_last < 250'000'000) {
        m_frames[m_next] = float((now - m_last) / 1e6);
        m_next = (m_next + 1) % int(m_frames.size());
        m_count = std::min(m_count + 1, int(m_frames.size()));
    }
    m_last = now;
}

void AppInfo::setSampling(bool on)
{
    m_sampling = on;
    if (!on)
        return;
    resetFrames();
}

void AppInfo::resetFrames()
{
    QMutexLocker lock(&m_frameMutex);
    m_count = m_next = 0;
    m_last = 0;
    m_p95 = m_avg = 0;
}

void AppInfo::sample()
{
    PROCESS_MEMORY_COUNTERS_EX pmc{};
    pmc.cb = sizeof(pmc);
    if (GetProcessMemoryInfo(GetCurrentProcess(), reinterpret_cast<PROCESS_MEMORY_COUNTERS *>(&pmc), sizeof(pmc))) {
        m_private = pmc.PrivateUsage / 1048576.0;
        m_working = pmc.WorkingSetSize / 1048576.0;
    }
    QMutexLocker lock(&m_frameMutex);
    m_fps = m_framesThisSecond;
    m_framesThisSecond = 0;
    if (m_window && m_window->screen())
        m_refresh = m_window->screen()->refreshRate();
    if (m_count > 0) {
        std::vector<float> sorted(m_frames.begin(), m_frames.begin() + m_count);
        std::sort(sorted.begin(), sorted.end());
        m_p95 = sorted[std::min(m_count - 1, int(m_count * 0.95))];
        double sum = 0;
        for (float f : sorted)
            sum += f;
        m_avg = sum / m_count;
        // a frame that took more than one and a half refreshes missed one
        const float late = 1500.0f / float(m_refresh > 1 ? m_refresh : 60);
        m_dropped = int(std::count_if(sorted.begin(), sorted.end(), [late](float f) { return f > late; }));
    }
    emit sampled();
}

QString AppInfo::summary() const
{
    return QStringLiteral("NextBox %1 · Qt %2 · %3 · text=%4\n"
                          "first frame %5 ms · frame avg %6 ms · p95 %7 ms (%8 frames)\n"
                          "private %9 MB · working set %10 MB")
        .arg(version(), qtVersion(), m_api, m_textRendering)
        .arg(m_firstFrame)
        .arg(m_avg, 0, 'f', 2)
        .arg(m_p95, 0, 'f', 2)
        .arg(m_count)
        .arg(m_private, 0, 'f', 1)
        .arg(m_working, 0, 'f', 1);
}

void AppInfo::trim()
{
    if (m_window) {
        if (auto *engine = qmlEngine(m_window)) {
            engine->collectGarbage();
            engine->trimComponentCache();
        }
    }
    QPixmapCache::clear();
    // pages the process no longer touches leave its working set
    SetProcessWorkingSetSize(GetCurrentProcess(), SIZE_T(-1), SIZE_T(-1));
}

void AppInfo::trimSoon()
{
    if (!m_trimTimer) {
        m_trimTimer = new QTimer(this);
        m_trimTimer->setSingleShot(true);
        m_trimTimer->setInterval(500);
        connect(m_trimTimer, &QTimer::timeout, this, &AppInfo::trim);
    }
    m_trimTimer->start();
}

void AppInfo::restSoon(bool on)
{
    if (!m_restTimer) {
        m_restTimer = new QTimer(this);
        m_restTimer->setSingleShot(true);
        m_restTimer->setInterval(4000);
        connect(m_restTimer, &QTimer::timeout, this, &AppInfo::rest);
    }
    if (on)
        m_restTimer->start();
    else
        m_restTimer->stop();
}

void AppInfo::rest()
{
    // About half of what the process holds after starting is touched once
    // (compiling shaders, reading fonts and pictures, building the first page)
    // and never again. Windows takes such pages back only when memory runs
    // short; here they are handed back as soon as the window is in the
    // background. What is needed again comes back by itself (measured: the
    // first frame after this takes about 60 ms).
    SetProcessWorkingSetSize(GetCurrentProcess(), SIZE_T(-1), SIZE_T(-1));
}

// "label|pattern|label|pattern" as the dialogs want it: parts ended by a zero, the list by two
static std::wstring dialogFilter(const QString &filter)
{
    std::wstring f = filter.toStdWString();
    f.push_back(L'|');
    std::replace(f.begin(), f.end(), L'|', L'\0');
    f.push_back(L'\0');
    return f;
}

QStringList AppInfo::pickFiles(const QString &title, const QString &filter, bool many)
{
    const std::wstring f = dialogFilter(filter), t = title.toStdWString();
    std::vector<wchar_t> buf(many ? 65536 : 4096, 0);
    OPENFILENAMEW o{};
    o.lStructSize = sizeof o;
    o.hwndOwner = m_window ? HWND(m_window->winId()) : nullptr;
    o.lpstrTitle = t.c_str();
    o.lpstrFilter = f.c_str();
    o.lpstrFile = buf.data();
    o.nMaxFile = DWORD(buf.size());
    o.Flags = OFN_EXPLORER | OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR | OFN_HIDEREADONLY | (many ? OFN_ALLOWMULTISELECT : 0);
    if (!GetOpenFileNameW(&o))
        return {};
    // one file: its path; several: the folder, then the names, each ended by a zero
    QStringList parts;
    for (const wchar_t *p = buf.data(); *p; p += wcslen(p) + 1)
        parts.append(QString::fromWCharArray(p));
    QStringList out;
    if (parts.size() == 1) {
        out.append(parts.first());
    } else {
        for (int i = 1; i < parts.size(); ++i)
            out.append(parts.first() + u'\\' + parts.at(i));
    }
    for (QString &s : out)
        s.replace(u'\\', u'/');
    return out;
}

QString AppInfo::pickSave(const QString &title, const QString &filter, const QString &name, const QString &suffix)
{
    const std::wstring f = dialogFilter(filter), t = title.toStdWString(), ext = suffix.toStdWString();
    std::vector<wchar_t> buf(4096, 0);
    name.left(1000).toWCharArray(buf.data());
    OPENFILENAMEW o{};
    o.lStructSize = sizeof o;
    o.hwndOwner = m_window ? HWND(m_window->winId()) : nullptr;
    o.lpstrTitle = t.c_str();
    o.lpstrFilter = f.c_str();
    o.lpstrFile = buf.data();
    o.nMaxFile = DWORD(buf.size());
    o.lpstrDefExt = ext.empty() ? nullptr : ext.c_str();
    o.Flags = OFN_EXPLORER | OFN_OVERWRITEPROMPT | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR | OFN_HIDEREADONLY;
    if (!GetSaveFileNameW(&o))
        return {};
    return QString::fromWCharArray(buf.data()).replace(u'\\', u'/');
}

QString AppInfo::scaleFile(const QString &installDir)
{
    return installDir + QStringLiteral("/config/interface.ini");
}

// The largest size at which the smallest window (1080 x 680) still fits the
// work area of the main screen. Called before Qt starts, when this process
// sees the screen in Windows' own scaled units.
int AppInfo::scaleMax()
{
    RECT area{};
    if (!SystemParametersInfoW(SPI_GETWORKAREA, 0, &area, 0))
        return 200;
    const double dpi = GetDpiForSystem() / 96.0;
    const double w = (area.right - area.left) / dpi, h = (area.bottom - area.top) / dpi;
    return std::clamp(int(std::min(w / 1080.0, h / 680.0) * 100), 100, 200);
}

// The size to run at: the one asked for on the command line (0: the saved
// one), between 80 and 200, and not more than the screen has room for.
int AppInfo::scaleFor(const QString &installDir, int asked)
{
    int scale = asked;
    if (scale <= 0)
        scale = QSettings(scaleFile(installDir), QSettings::IniFormat).value(QStringLiteral("scale"), 100).toInt();
    if (scale < 80 || scale > 200)
        scale = 100;
    return scale > 100 ? std::min(scale, scaleMax()) : scale;
}

void AppInfo::setUiScale(const QString &installDir, int active, int largest)
{
    m_installDir = installDir;
    m_scale = active;
    m_scaleMax = largest;
    const int saved = QSettings(scaleFile(installDir), QSettings::IniFormat).value(QStringLiteral("scale"), 100).toInt();
    m_scaleWanted = saved >= 80 && saved <= 200 ? saved : 100;
}

void AppInfo::wantUiScale(int percent)
{
    percent = std::clamp(percent, 80, 200);
    if (percent == m_scaleWanted || m_installDir.isEmpty())
        return;
    QDir().mkpath(m_installDir + QStringLiteral("/config"));
    QSettings file(scaleFile(m_installDir), QSettings::IniFormat);
    if (percent == 100)
        file.remove(QStringLiteral("scale"));
    else
        file.setValue(QStringLiteral("scale"), percent);
    file.sync();
    m_scaleWanted = percent;
    emit uiScaleWantedChanged();
}

void AppInfo::reopen(const QStringList &args)
{
    // the new one waits for this one to be gone (one interface per user)
    QStringList all{QStringLiteral("--after"), QString::number(QCoreApplication::applicationPid())};
    all += args;
    // the new one opens where this one is
    WindowPlace::instance()->save();
    if (QProcess::startDetached(QCoreApplication::applicationFilePath(), all, m_installDir.isEmpty() ? QDir::currentPath() : m_installDir))
        // exit, not quit: quit asks the windows to close first, and the main window answers
        // a close by staying in the tray (关闭窗口时留在托盘), which calls the quit off
        QCoreApplication::exit(0);
}

bool AppInfo::shiftDown() const
{
    return QGuiApplication::queryKeyboardModifiers().testFlag(Qt::ShiftModifier);
}

QString AppInfo::clipboardText() const
{
    if (m_probing)
        return m_probeClipboard;
    return QGuiApplication::clipboard()->text();
}

void AppInfo::setClipboardText(const QString &text) const
{
    if (m_probing) {
        m_probeClipboard = text;
        return;
    }
    QGuiApplication::clipboard()->setText(text);
}

// What QtGui offers QtTest: an event put through the window system's own way in, so
// that it reaches the window, its handlers and its shortcuts as one of Windows' does.
Q_GUI_EXPORT void qt_handleMouseEvent(QWindow *window, const QPointF &local, const QPointF &global, Qt::MouseButtons state,
                                      Qt::MouseButton button, QEvent::Type type, Qt::KeyboardModifiers mods, int timestamp);
Q_GUI_EXPORT void qt_handleKeyEvent(QWindow *window, QEvent::Type t, int k, Qt::KeyboardModifiers mods, const QString &text, bool autorep, ushort count);

void AppInfo::probeClick(double x, double y, int modifiers, int button)
{
    if (!m_probing || !m_window)
        return;
    // (a second apart by their own clock: two clicks are never a double click)
    static int at = 100000;
    at += 1000;
    const QPointF local(x, y);
    const QPointF global = m_window->mapToGlobal(local);
    const Qt::MouseButton b = button ? Qt::MouseButton(button) : Qt::LeftButton;
    const Qt::KeyboardModifiers mods(modifiers);
    qt_handleMouseEvent(m_window, local, global, b, b, QEvent::MouseButtonPress, mods, at);
    qt_handleMouseEvent(m_window, local, global, Qt::NoButton, b, QEvent::MouseButtonRelease, mods, at + 40);
}

void AppInfo::probeKey(int key, int modifiers)
{
    if (!m_probing || !m_window)
        return;
    const Qt::KeyboardModifiers mods(modifiers);
    qt_handleKeyEvent(m_window, QEvent::KeyPress, key, mods, QString(), false, 1);
    qt_handleKeyEvent(m_window, QEvent::KeyRelease, key, mods, QString(), false, 1);
}

double AppInfo::primaryHz() const
{
    const QScreen *s = QGuiApplication::primaryScreen();
    return s ? s->refreshRate() : 0;
}
