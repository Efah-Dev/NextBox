// The notification-area icon of the prototype. In the finished program the
// core process owns the icon and only asks the interface to show the menu;
// here the interface has it, to try the menu and to time how fast it opens.
#pragma once

#include <QAbstractNativeEventFilter>
#include <QObject>
#include <QQmlEngine>
#include <QRect>

class QQuickWindow;
#include <QWindow>

class TrayIcon : public QObject, public QAbstractNativeEventFilter {
    Q_OBJECT
    QML_ELEMENT
    QML_SINGLETON

public:
    static TrayIcon *instance();
    static TrayIcon *create(QQmlEngine *, QJSEngine *);
    ~TrayIcon() override;

    void attach(QQuickWindow *window);
    void remove();
    bool nativeEventFilter(const QByteArray &type, void *message, qintptr *result) override;

    // where a menu of this size opens: beside the pointer, inside the work
    // area, against the taskbar. edge is "bottom" when it grows upwards.
    Q_INVOKABLE QRect place(int width, int height) const;
    Q_INVOKABLE QString edge() const;
    // Puts a shown window at the point of the click (screen pixels; -1: where
    // the pointer is now); margin is the empty rim of the window around its
    // card. Returns "bottom" when the card should grow upwards, else "top".
    // for the probe: the window's rectangle and the pointer, in screen pixels
    Q_INVOKABLE QString placeOf(QWindow *window) const;
    // A mouse button is down and the pointer is not over the window: somebody
    // clicked elsewhere. (Asked a few times a second while the tray menu is
    // open. Windows only tells a window that it lost the focus if it had it,
    // and it does not always give it to a menu opened from another process's
    // tray icon.)
    Q_INVOKABLE bool pressedOutside(QWindow *window) const;
    // makes the window the one that has the keyboard, as far as Windows allows
    Q_INVOKABLE void bringToFront(QWindow *window) const;
    Q_INVOKABLE QString moveToClick(QWindow *window, int x, int y, int margin) const;

signals:
    // a right click on the icon: open the menu
    void activated();
    // a left click: show the main window
    void showWindow();

private:
    explicit TrayIcon(QObject *parent = nullptr);
    quintptr m_hwnd = 0;
    bool m_added = false;
};
