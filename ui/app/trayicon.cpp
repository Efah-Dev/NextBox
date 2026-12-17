#include "trayicon.h"

#include <QCursor>
#include <QGuiApplication>
#include <QImage>
#include <QPainter>
#include <QQuickWindow>
#include <QScreen>
#include <QSvgRenderer>

#include <windows.h>
#include <shellapi.h>

namespace {
const UINT kTrayMessage = WM_APP + 41;
const UINT kTrayId = 1;
}

TrayIcon *TrayIcon::instance()
{
    static TrayIcon *self = new TrayIcon;
    return self;
}

TrayIcon *TrayIcon::create(QQmlEngine *, QJSEngine *)
{
    auto *self = instance();
    QJSEngine::setObjectOwnership(self, QJSEngine::CppOwnership);
    return self;
}

TrayIcon::TrayIcon(QObject *parent) : QObject(parent) {}
TrayIcon::~TrayIcon() { remove(); }

void TrayIcon::attach(QQuickWindow *window)
{
    m_hwnd = quintptr(window->winId());
    qApp->installNativeEventFilter(this);

    // the paw on a white rounded square, as in the title bar
    const int size = GetSystemMetrics(SM_CXSMICON) * 2;
    QImage image(size, size, QImage::Format_ARGB32_Premultiplied);
    image.fill(Qt::transparent);
    {
        QPainter p(&image);
        p.setRenderHint(QPainter::Antialiasing);
        p.setPen(Qt::NoPen);
        p.setBrush(Qt::white);
        p.drawRoundedRect(QRectF(0, 0, size, size), size * 0.28, size * 0.28);
        QSvgRenderer paw(QStringLiteral(":/qt/qml/NextBox/assets/paw.svg"));
        const qreal m = size * 0.14;
        paw.render(&p, QRectF(m, m, size - 2 * m, size - 2 * m));
    }
    NOTIFYICONDATAW data{};
    data.cbSize = sizeof(data);
    data.hWnd = HWND(m_hwnd);
    data.uID = kTrayId;
    data.uFlags = NIF_ICON | NIF_MESSAGE | NIF_TIP;
    data.uCallbackMessage = kTrayMessage;
    data.hIcon = image.toHICON();
    wcscpy_s(data.szTip, L"NextBox");
    m_added = Shell_NotifyIconW(NIM_ADD, &data);
    if (data.hIcon)
        DestroyIcon(data.hIcon);
}

void TrayIcon::remove()
{
    if (!m_added)
        return;
    NOTIFYICONDATAW data{};
    data.cbSize = sizeof(data);
    data.hWnd = HWND(m_hwnd);
    data.uID = kTrayId;
    Shell_NotifyIconW(NIM_DELETE, &data);
    m_added = false;
}

bool TrayIcon::nativeEventFilter(const QByteArray &, void *message, qintptr *)
{
    const MSG *msg = static_cast<const MSG *>(message);
    if (msg->message == kTrayMessage && msg->hwnd == HWND(m_hwnd)) {
        const UINT event = LOWORD(msg->lParam);
        if (event == WM_RBUTTONUP)
            emit activated();
        else if (event == WM_LBUTTONUP)
            emit showWindow();
        return true;
    }
    return false;
}

QString TrayIcon::edge() const
{
    const QScreen *screen = QGuiApplication::screenAt(QCursor::pos());
    if (!screen)
        screen = QGuiApplication::primaryScreen();
    // a taskbar at the top leaves the work area starting lower
    return screen->availableGeometry().top() > screen->geometry().top() ? QStringLiteral("top") : QStringLiteral("bottom");
}

QRect TrayIcon::place(int width, int height) const
{
    const QPoint at = QCursor::pos();
    const QScreen *screen = QGuiApplication::screenAt(at);
    if (!screen)
        screen = QGuiApplication::primaryScreen();
    const QRect work = screen->availableGeometry();
    int x = qBound(work.left(), at.x() - width / 2, work.right() - width + 1);
    int y = edge() == QLatin1String("top") ? work.top() : work.bottom() - height + 1;
    return QRect(x, y, width, height);
}

QString TrayIcon::moveToClick(QWindow *window, int x, int y, int margin) const
{
    if (!window)
        return QStringLiteral("bottom");
    POINT at{x, y};
    if (x < 0 && y < 0)
        GetCursorPos(&at);
    // Everything in screen pixels: Qt's own coordinates differ from screen to
    // screen when their scales do. The rule is the one of NextBox 2: the card's
    // left edge at the click, its lower edge at the click (on the taskbar
    // itself: at the taskbar), moved only as far as the screen needs.
    MONITORINFO mi{};
    mi.cbSize = sizeof(mi);
    GetMonitorInfoW(MonitorFromPoint(at, MONITOR_DEFAULTTONEAREST), &mi);
    const RECT work = mi.rcWork;
    const bool below = at.y > (work.top + work.bottom) / 2;
    const HWND hwnd = HWND(window->winId());
    // twice: moved to a screen of another scale, the window changes its size
    for (int pass = 0; pass < 2; ++pass) {
        RECT own;
        GetWindowRect(hwnd, &own);
        const long w = own.right - own.left, h = own.bottom - own.top;
        const long m = long(margin * window->devicePixelRatio() + 0.5);
        const long left = qBound<long>(work.left, at.x - m, qMax<long>(work.left, work.right - w));
        long upper;
        if (below)
            upper = qMax<long>(work.top, qMin<long>(work.bottom, at.y) - h); // the card ends at the window's lower edge
        else
            upper = qMin<long>(qMax<long>(work.top, at.y), qMax<long>(work.top, work.bottom - h));
        if (own.left == left && own.top == upper)
            break;
        SetWindowPos(hwnd, HWND_TOPMOST, int(left), int(upper), 0, 0, SWP_NOSIZE | SWP_NOACTIVATE);
    }
    return below ? QStringLiteral("bottom") : QStringLiteral("top");
}

QString TrayIcon::placeOf(QWindow *window) const
{
    if (!window)
        return {};
    RECT r;
    GetWindowRect(HWND(window->winId()), &r);
    POINT at;
    GetCursorPos(&at);
    return QStringLiteral("window %1,%2 %3x%4 pointer %5,%6").arg(r.left).arg(r.top).arg(r.right - r.left).arg(r.bottom - r.top).arg(at.x).arg(at.y);
}

bool TrayIcon::pressedOutside(QWindow *window) const
{
    if (!window)
        return false;
    const bool down = (GetAsyncKeyState(VK_LBUTTON) | GetAsyncKeyState(VK_RBUTTON) | GetAsyncKeyState(VK_MBUTTON)) & 0x8000;
    if (!down)
        return false;
    RECT r;
    GetWindowRect(HWND(window->winId()), &r);
    POINT at;
    GetCursorPos(&at);
    return !PtInRect(&r, at);
}

void TrayIcon::bringToFront(QWindow *window) const
{
    if (window)
        SetForegroundWindow(HWND(window->winId()));
}
