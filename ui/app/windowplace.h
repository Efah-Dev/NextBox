// Where the main window was and how large: it opens there again.
//
// Kept in config\interface.ini, [window]: the place (left, top: the corner of
// the window when it is not maximised, in the screen's own pixels), the size
// (width, height: in the interface's units, as Main.qml counts them, so the
// layout comes back as it was whatever the scale) and whether it was
// maximised. Read before the window is made, and brought on to a screen that
// is there now: another resolution, a monitor that is gone, another 界面大小.
//
// Written when the interface quits, and also a moment after the window was
// moved or resized and when it hides to the tray: the end of a Windows
// session may not let the program quit in order.
#pragma once

#include <QObject>
#include <QRect>
#include <QSize>
#include <QString>

class QQuickWindow;
class QTimer;

class WindowPlace : public QObject {
    Q_OBJECT

public:
    static WindowPlace *instance();

    struct Start {
        bool known = false;     // something was kept: geometry is where to open
        QRect geometry;         // in the interface's units
        bool maximized = false;
    };
    // What to open with. Needs the screens: call it once the application object exists.
    static Start read(const QString &installDir, const QSize &minimum);

    // From here on the window's place is kept (not called for the probes or with --size).
    void attach(QQuickWindow *window, const QString &installDir, const Start &start);
    // now, if it differs from what the file has
    void save();

private:
    explicit WindowPlace(QObject *parent = nullptr);

    QQuickWindow *m_window = nullptr;
    QTimer *m_soon = nullptr;
    QString m_file;
    bool m_shown = false;       // nothing is kept of a window that was never on screen
    bool m_maximized = false;   // as it was last seen on screen
    // what the file has
    QRect m_kept;
    bool m_keptMaximized = false;
    bool m_keptKnown = false;
};
