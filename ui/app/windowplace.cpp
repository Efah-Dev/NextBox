#include "windowplace.h"
#include "appinfo.h"

#include <QDir>
#include <QFileInfo>
#include <QGuiApplication>
#include <QQuickWindow>
#include <QScreen>
#include <QSettings>
#include <QTimer>
#include <algorithm>

#include <windows.h>

using namespace Qt::StringLiterals;

namespace {
// Qt's screen for a monitor of Windows: a screen's corner is the same in Qt's
// units and in the screen's own pixels (only what is on it is scaled).
QScreen *screenOf(HMONITOR monitor)
{
    MONITORINFO info{};
    info.cbSize = sizeof info;
    if (monitor && GetMonitorInfoW(monitor, &info)) {
        const QPoint corner(info.rcMonitor.left, info.rcMonitor.top);
        for (QScreen *s : QGuiApplication::screens())
            if (s->geometry().topLeft() == corner)
                return s;
    }
    return QGuiApplication::primaryScreen();
}
}

WindowPlace *WindowPlace::instance()
{
    static WindowPlace *self = new WindowPlace;
    return self;
}

WindowPlace::WindowPlace(QObject *parent) : QObject(parent) {}

WindowPlace::Start WindowPlace::read(const QString &installDir, const QSize &minimum)
{
    Start out;
    QSettings file(AppInfo::scaleFile(installDir), QSettings::IniFormat);
    file.beginGroup(u"window"_s);
    bool okX = false, okY = false, okW = false, okH = false;
    const int left = file.value(u"left"_s).toInt(&okX), top = file.value(u"top"_s).toInt(&okY);
    int width = file.value(u"width"_s).toInt(&okW), height = file.value(u"height"_s).toInt(&okH);
    if (!okX || !okY || !okW || !okH || width <= 0 || height <= 0)
        return out;

    // the screen it was on, or the one nearest to where it was
    const POINT corner{left, top};
    QScreen *screen = screenOf(MonitorFromPoint(corner, MONITOR_DEFAULTTONEAREST));
    if (!screen)
        return out;
    const qreal f = screen->devicePixelRatio();
    const QPoint origin = screen->geometry().topLeft();
    const QRect room = screen->availableGeometry();

    // not smaller than the window can be, not larger than the screen has room for
    width = std::max(minimum.width(), std::min(width, room.width()));
    height = std::max(minimum.height(), std::min(height, room.height()));
    int x = origin.x() + qRound((left - origin.x()) / f), y = origin.y() + qRound((top - origin.y()) / f);
    // all of it on the screen (its upper left corner first, should the screen be smaller than the window)
    x = std::max(room.left(), std::min(x, room.left() + room.width() - width));
    y = std::max(room.top(), std::min(y, room.top() + room.height() - height));

    out.known = true;
    out.geometry = QRect(x, y, width, height);
    out.maximized = file.value(u"maximized"_s).toBool();
    return out;
}

void WindowPlace::attach(QQuickWindow *window, const QString &installDir, const Start &start)
{
    m_window = window;
    m_file = AppInfo::scaleFile(installDir);
    m_maximized = start.known && start.maximized;
    m_shown = window->isVisible();

    m_soon = new QTimer(this);
    m_soon->setSingleShot(true);
    m_soon->setInterval(600);
    connect(m_soon, &QTimer::timeout, this, &WindowPlace::save);
    auto soon = [this] { if (m_shown) m_soon->start(); };
    connect(window, &QWindow::xChanged, this, soon);
    connect(window, &QWindow::yChanged, this, soon);
    connect(window, &QWindow::widthChanged, this, soon);
    connect(window, &QWindow::heightChanged, this, soon);
    connect(window, &QWindow::visibilityChanged, this, [this](QWindow::Visibility v) {
        // (minimised or hidden it is still what it was before)
        if (v == QWindow::Maximized || v == QWindow::FullScreen)
            m_maximized = true;
        else if (v == QWindow::Windowed)
            m_maximized = false;
        if (v == QWindow::Windowed || v == QWindow::Maximized || v == QWindow::FullScreen)
            m_shown = true;
        if (v == QWindow::Hidden)
            save();           // to the tray: the session may end without another word
        else if (m_shown)
            m_soon->start();
    });
    connect(qApp, &QCoreApplication::aboutToQuit, this, &WindowPlace::save);
    // Windows is shutting down or the user signs out
    connect(qApp, &QGuiApplication::commitDataRequest, this, &WindowPlace::save, Qt::DirectConnection);
}

void WindowPlace::save()
{
    if (!m_window || !m_shown)
        return;
    if (m_soon)
        m_soon->stop();
    const HWND hwnd = HWND(m_window->winId());
    // Where the window is when it is neither maximised nor minimised: Windows
    // knows that also while it is, and while it is hidden.
    WINDOWPLACEMENT placement{};
    placement.length = sizeof placement;
    if (!GetWindowPlacement(hwnd, &placement))
        return;
    RECT normal = placement.rcNormalPosition;
    // (given relative to the work area of its monitor: without the taskbar where that is at the top or the left)
    const HMONITOR monitor = MonitorFromRect(&normal, MONITOR_DEFAULTTONEAREST);
    MONITORINFO info{};
    info.cbSize = sizeof info;
    if (GetMonitorInfoW(monitor, &info))
        OffsetRect(&normal, info.rcWork.left - info.rcMonitor.left, info.rcWork.top - info.rcMonitor.top);

    // its size in the interface's units: the window's own while it is at that
    // place, else worked out from the scale of the screen the place is on
    QSize size;
    RECT now{};
    if (m_window->visibility() == QWindow::Windowed && GetWindowRect(hwnd, &now) && EqualRect(&now, &normal)) {
        size = m_window->size();
    } else {
        const QScreen *screen = screenOf(monitor);
        const qreal f = screen ? screen->devicePixelRatio() : 1.0;
        size = QSize(qRound((normal.right - normal.left) / f), qRound((normal.bottom - normal.top) / f));
    }
    if (size.width() <= 0 || size.height() <= 0)
        return;

    const QRect place(normal.left, normal.top, size.width(), size.height());
    if (m_keptKnown && place == m_kept && m_maximized == m_keptMaximized)
        return;
    QDir().mkpath(QFileInfo(m_file).absolutePath());
    QSettings file(m_file, QSettings::IniFormat);
    file.beginGroup(u"window"_s);
    file.setValue(u"left"_s, place.x());
    file.setValue(u"top"_s, place.y());
    file.setValue(u"width"_s, place.width());
    file.setValue(u"height"_s, place.height());
    file.setValue(u"maximized"_s, m_maximized);
    file.endGroup();
    file.sync();
    m_kept = place;
    m_keptMaximized = m_maximized;
    m_keptKnown = true;
}
