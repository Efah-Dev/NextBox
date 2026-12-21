#include "windowframe.h"

#include <QGuiApplication>
#include <QQuickWindow>

#include <windows.h>
#include <windowsx.h>
#include <dwmapi.h>

WindowFrame *WindowFrame::instance()
{
    static WindowFrame *self = new WindowFrame;
    return self;
}

WindowFrame *WindowFrame::create(QQmlEngine *, QJSEngine *)
{
    auto *self = instance();
    QJSEngine::setObjectOwnership(self, QJSEngine::CppOwnership);
    return self;
}

WindowFrame::WindowFrame(QObject *parent) : QObject(parent) {}

void WindowFrame::attach(QQuickWindow *window)
{
    m_window = window;
    m_hwnd = quintptr(window->winId());
    qApp->installNativeEventFilter(this);
    applyStyle();
    // the backdrop is there from the start (the interface covers it unless Mica is chosen)
    setMica(micaSupported(), m_micaDark);
    if (ownEdge()) {
        // one row of the frame kept at the bottom: with it Windows 10 gives the window its shadow
        const MARGINS margins{0, 0, 0, 1};
        DwmExtendFrameIntoClientArea(HWND(m_hwnd), &margins);
    }
    const int round = 2; // DWMWCP_ROUND
    DwmSetWindowAttribute(HWND(m_hwnd), 33 /* DWMWA_WINDOW_CORNER_PREFERENCE */, &round, sizeof(round));
}

// A frameless Qt window is a plain popup to Windows. With a caption and a
// sizing frame in its style (never drawn: see WM_NCCALCSIZE) Windows treats
// it as an ordinary window again.
void WindowFrame::applyStyle()
{
    const HWND hwnd = HWND(m_hwnd);
    const LONG_PTR want = WS_CAPTION | WS_THICKFRAME | WS_MINIMIZEBOX | WS_MAXIMIZEBOX | WS_SYSMENU;
    const LONG_PTR style = GetWindowLongPtrW(hwnd, GWL_STYLE);
    if ((style & want) == want)
        return;
    SetWindowLongPtrW(hwnd, GWL_STYLE, style | want);
    SetWindowPos(hwnd, nullptr, 0, 0, 0, 0, SWP_FRAMECHANGED | SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_NOACTIVATE);
}

void WindowFrame::setMaxButton(qreal x, qreal y, qreal width, qreal height)
{
    m_maxButton = QRectF(x, y, width, height);
}

void WindowFrame::setMax(bool hovered, bool pressed)
{
    if (hovered == m_hovered && pressed == m_pressed)
        return;
    m_hovered = hovered;
    m_pressed = pressed;
    emit maxChanged();
}

bool WindowFrame::nativeEventFilter(const QByteArray &, void *message, qintptr *result)
{
    const MSG *msg = static_cast<const MSG *>(message);
    const HWND hwnd = HWND(m_hwnd);
    if (!m_hwnd || msg->hwnd != hwnd)
        return false;
    // Messages taken from the queue (mouse buttons among them) are shown to this
    // filter by the event dispatcher before they are dispatched, and that call has
    // no place for a result: writing one crashed the program on a click on the
    // maximise button.
    qintptr unused = 0;
    if (!result)
        result = &unused;

    switch (msg->message) {
    case WM_NCCALCSIZE: {
        if (!msg->wParam)
            return false;
        // The client area is the whole window. A maximised window reaches
        // past the screen by the width of its frame: that part is given back.
        if (IsZoomed(hwnd)) {
            auto *params = reinterpret_cast<NCCALCSIZE_PARAMS *>(msg->lParam);
            const UINT dpi = GetDpiForWindow(hwnd);
            const int frame = GetSystemMetricsForDpi(SM_CXSIZEFRAME, dpi) + GetSystemMetricsForDpi(SM_CXPADDEDBORDER, dpi);
            params->rgrc[0].left += frame;
            params->rgrc[0].top += frame;
            params->rgrc[0].right -= frame;
            params->rgrc[0].bottom -= frame;
        }
        *result = 0;
        return true;
    }
    case WM_NCHITTEST: {
        POINT pt{GET_X_LPARAM(msg->lParam), GET_Y_LPARAM(msg->lParam)};
        RECT rect;
        GetWindowRect(hwnd, &rect);
        const qreal scale = m_window->devicePixelRatio();
        if (!IsZoomed(hwnd)) {
            const int edge = int(6 * scale);
            const bool left = pt.x < rect.left + edge, right = pt.x >= rect.right - edge;
            const bool top = pt.y < rect.top + edge, bottom = pt.y >= rect.bottom - edge;
            const int hit = top && left ? HTTOPLEFT : top && right ? HTTOPRIGHT : bottom && left ? HTBOTTOMLEFT
                          : bottom && right ? HTBOTTOMRIGHT : left ? HTLEFT : right ? HTRIGHT : top ? HTTOP : bottom ? HTBOTTOM : 0;
            if (hit) {
                *result = hit;
                return true;
            }
        }
        ScreenToClient(hwnd, &pt);
        if (m_maxButton.contains(QPointF(pt.x / scale, pt.y / scale))) {
            *result = HTMAXBUTTON; // Windows 11 opens the snap layouts over it
            return true;
        }
        *result = HTCLIENT;
        return true;
    }
    case WM_NCMOUSEMOVE:
        if (msg->wParam == HTMAXBUTTON) {
            setMax(true, m_pressed);
            TRACKMOUSEEVENT track{sizeof(track), TME_LEAVE | TME_NONCLIENT, hwnd, 0};
            TrackMouseEvent(&track);
        } else {
            setMax(false, false);
        }
        return false;
    case WM_NCMOUSELEAVE:
    case WM_MOUSEMOVE:
        setMax(false, false);
        return false;
    case WM_NCLBUTTONDOWN:
    case WM_NCLBUTTONDBLCLK:
        if (msg->wParam == HTMAXBUTTON) {
            setMax(true, true);
            *result = 0;
            return true; // Windows would draw its own button otherwise
        }
        return false;
    case WM_NCLBUTTONUP:
        if (msg->wParam == HTMAXBUTTON) {
            const bool wasPressed = m_pressed;
            setMax(true, false);
            if (wasPressed)
                ShowWindow(hwnd, IsZoomed(hwnd) ? SW_RESTORE : SW_MAXIMIZE);
            *result = 0;
            return true;
        }
        return false;
    case WM_STYLECHANGED:
        // Qt writes the style again when the window's state changes
        if (msg->wParam == WPARAM(GWL_STYLE))
            applyStyle();
        return false;
    }
    return false;
}

static DWORD windowsBuild()
{
    OSVERSIONINFOEXW v{};
    v.dwOSVersionInfoSize = sizeof(v);
    using Fn = LONG(WINAPI *)(OSVERSIONINFOEXW *);
    if (auto fn = Fn(GetProcAddress(GetModuleHandleW(L"ntdll.dll"), "RtlGetVersion")))
        fn(&v);
    return v.dwBuildNumber;
}

// Windows 11 draws a line, round corners and a shadow around every window.
// Before it (Windows 10) a window whose frame is not drawn has no line at
// all: on a white window behind it the edge cannot be seen.
bool WindowFrame::ownEdge() const
{
    return windowsBuild() < 22000;
}

bool WindowFrame::micaSupported() const
{
    OSVERSIONINFOEXW v{};
    v.dwOSVersionInfoSize = sizeof(v);
    using Fn = LONG(WINAPI *)(OSVERSIONINFOEXW *);
    if (auto fn = Fn(GetProcAddress(GetModuleHandleW(L"ntdll.dll"), "RtlGetVersion")))
        fn(&v);
    return v.dwBuildNumber >= 22621;
}

void WindowFrame::setMica(bool on, bool dark)
{
    m_mica = on;
    m_micaDark = dark;
    if (!m_hwnd || !micaSupported())
        return;
    const HWND hwnd = HWND(m_hwnd);
    const BOOL useDark = dark;
    DwmSetWindowAttribute(hwnd, 20 /* DWMWA_USE_IMMERSIVE_DARK_MODE */, &useDark, sizeof(useDark));
    const int backdrop = on ? 2 /* DWMSBT_MAINWINDOW: Mica */ : 1 /* none */;
    DwmSetWindowAttribute(hwnd, 38 /* DWMWA_SYSTEMBACKDROP_TYPE */, &backdrop, sizeof(backdrop));
    // the backdrop shows where the frame is extended into the client area
    const MARGINS margins = on ? MARGINS{-1, -1, -1, -1} : MARGINS{0, 0, 0, 0};
    DwmExtendFrameIntoClientArea(hwnd, &margins);
}
