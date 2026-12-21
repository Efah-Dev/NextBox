// The window has no title bar of its own, yet stays a normal window to
// Windows: it keeps the shadow, the rounded corners, the minimise and
// maximise animations, resizing from its edges and the snap layouts that
// open over the maximise button. The whole window is client area
// (WM_NCCALCSIZE); the edges and the maximise button are reported to Windows
// by hit testing.
#pragma once

#include <QAbstractNativeEventFilter>
#include <QObject>
#include <QQmlEngine>
#include <QRectF>

class QQuickWindow;

class WindowFrame : public QObject, public QAbstractNativeEventFilter {
    Q_OBJECT
    QML_ELEMENT
    QML_SINGLETON
    // The maximise button belongs to Windows (for the snap layouts), so the
    // pointer over it never reaches the scene: the title bar draws its hover
    // and pressed looks from these.
    Q_PROPERTY(bool maxHovered READ maxHovered NOTIFY maxChanged)
    Q_PROPERTY(bool maxPressed READ maxPressed NOTIFY maxChanged)
    // Windows 11 22H2 and later can draw Mica behind the window
    Q_PROPERTY(bool micaSupported READ micaSupported CONSTANT)
    // Windows draws no edge around the window (before Windows 11): the interface draws its own line
    Q_PROPERTY(bool ownEdge READ ownEdge CONSTANT)

public:
    static WindowFrame *instance();
    static WindowFrame *create(QQmlEngine *, QJSEngine *);

    void attach(QQuickWindow *window);
    bool maxHovered() const { return m_hovered; }
    bool maxPressed() const { return m_pressed; }

    // where the maximise button is, in the window's own coordinates
    Q_INVOKABLE void setMaxButton(qreal x, qreal y, qreal width, qreal height);
    bool micaSupported() const;
    bool ownEdge() const;
    // Mica behind the window, in the light or the dark tone (the window itself must then be see-through)
    Q_INVOKABLE void setMica(bool on, bool dark);

    bool nativeEventFilter(const QByteArray &type, void *message, qintptr *result) override;

signals:
    void maxChanged();

private:
    explicit WindowFrame(QObject *parent = nullptr);
    void applyStyle();
    void setMax(bool hovered, bool pressed);

    QQuickWindow *m_window = nullptr;
    quintptr m_hwnd = 0;
    QRectF m_maxButton;
    bool m_hovered = false;
    bool m_pressed = false;
    // asked for before the window was there: applied when it is
    bool m_mica = false;
    bool m_micaDark = false;
};
