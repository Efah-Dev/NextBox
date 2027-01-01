// What the debug overlay and the probe read: frame times, memory, the
// graphics API, and the switches that only exist while developing.
#pragma once

#include <QElapsedTimer>
#include <QMutex>
#include <QObject>
#include <QQmlEngine>
#include <QString>
#include <array>

class QQuickWindow;

class AppInfo : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_SINGLETON

    Q_PROPERTY(QString version READ version CONSTANT)
    Q_PROPERTY(QString qtVersion READ qtVersion CONSTANT)
    Q_PROPERTY(QString graphicsApi READ graphicsApi NOTIFY sampled)
    Q_PROPERTY(QString textRendering READ textRendering CONSTANT)
    Q_PROPERTY(double frameP95 READ frameP95 NOTIFY sampled)
    Q_PROPERTY(double frameAvg READ frameAvg NOTIFY sampled)
    Q_PROPERTY(int fps READ fps NOTIFY sampled)
    Q_PROPERTY(double privateMb READ privateMb NOTIFY sampled)
    Q_PROPERTY(double workingSetMb READ workingSetMb NOTIFY sampled)
    Q_PROPERTY(int firstFrameMs READ firstFrameMs NOTIFY sampled)
    Q_PROPERTY(QString monoFamily READ monoFamily CONSTANT)
    Q_PROPERTY(QString uiFamily READ uiFamily CONSTANT)
    // --mock: no core process, the pages show made-up figures
    Q_PROPERTY(bool mock READ mock CONSTANT)
    // for experiments: every weight asked of the variable font times this
    Q_PROPERTY(double weightScale READ weightScale CONSTANT)
    // the screen's refresh rate, and how many of the sampled frames missed a refresh
    Q_PROPERTY(double refreshHz READ refreshHz NOTIFY sampled)
    Q_PROPERTY(int dropped READ dropped NOTIFY sampled)
    // the refresh rate of the primary screen, which may not be the window's
    Q_PROPERTY(double primaryHz READ primaryHz NOTIFY sampled)
    Q_PROPERTY(int sampledFrames READ sampledFrames NOTIFY sampled)
    // 界面大小 (设置 → 外观): the size the interface runs at in percent (on top of Windows'
    // own scaling), the largest this screen has room for, and the one that was chosen and
    // applies the next time the interface opens (reopen)
    Q_PROPERTY(int uiScale READ uiScale CONSTANT)
    Q_PROPERTY(int uiScaleMax READ uiScaleMax CONSTANT)
    Q_PROPERTY(int uiScaleWanted READ uiScaleWanted NOTIFY uiScaleWantedChanged)

public:
    static AppInfo *instance();
    static AppInfo *create(QQmlEngine *, QJSEngine *);

    void attach(QQuickWindow *window, qint64 processStartMs);
    void setTextRendering(const QString &name) { m_textRendering = name; }
    void setMonoFamily(const QString &family) { m_mono = family; }
    void setUiFamily(const QString &family) { m_ui = family; }
    void setMock(bool on) { m_mock = on; }
    bool mock() const { return m_mock; }
    double weightScale() const { return m_weightScale; }
    void setWeightScale(double s) { m_weightScale = s; }
    double refreshHz() const { return m_refresh; }
    double primaryHz() const;
    int dropped() const { return m_dropped; }
    int sampledFrames() const { return m_count; }
    // read before Qt starts (main.cpp): the file the size is kept in, what the screen fits, the size in use
    static QString scaleFile(const QString &installDir);
    static int scaleMax();
    static int scaleFor(const QString &installDir, int asked);
    void setUiScale(const QString &installDir, int active, int largest);
    int uiScale() const { return m_scale; }
    int uiScaleMax() const { return m_scaleMax; }
    int uiScaleWanted() const { return m_scaleWanted; }
    Q_INVOKABLE void wantUiScale(int percent);
    // Opens the interface again with args and closes this one: the size is read when it
    // starts. The core, and with it the connection, is another process and stays.
    Q_INVOKABLE void reopen(const QStringList &args);
    // What a run of the interface that ended badly left (main.cpp writes it), once: "" when nothing.
    Q_INVOKABLE QString takeCrash();
    static void setCrashFile(const QString &path);
    Q_INVOKABLE QString clipboardText() const;
    // Shift is held down right now (a click that means "the other way")
    Q_INVOKABLE bool shiftDown() const;
    Q_INVOKABLE void setClipboardText(const QString &text) const;
    // For the probes (--probe) alone: a click and a key press handed to the window as the
    // system would hand them, with the modifier keys held (x and y in the window; button
    // 0 = the left one). While probing, the clipboard is one of the probe's own: what a
    // probe copies does not take the place of what the user has copied.
    void setProbing(bool on) { m_probing = on; }
    Q_INVOKABLE void probeClick(double x, double y, int modifiers, int button);
    Q_INVOKABLE void probeKey(int key, int modifiers);

    QString version() const;
    QString qtVersion() const;
    QString graphicsApi() const { return m_api; }
    QString textRendering() const { return m_textRendering; }
    double frameP95() const { return m_p95; }
    double frameAvg() const { return m_avg; }
    int fps() const { return m_fps; }
    double privateMb() const { return m_private; }
    double workingSetMb() const { return m_working; }
    int firstFrameMs() const { return m_firstFrame; }
    QString monoFamily() const { return m_mono; }
    QString uiFamily() const { return m_ui; }

    // Frame times are only collected while something asks for them.
    Q_INVOKABLE void setSampling(bool on);
    Q_INVOKABLE void resetFrames();
    Q_INVOKABLE QString summary() const;
    // hidden to the tray: give back what can be made again
    Q_INVOKABLE void trim();
    // trim() half a second from now, when the window has gone. Counted here: a QML
    // Timer stands still while no window is shown, and the memory was never given back.
    Q_INVOKABLE void trimSoon();
    // the window went to the background: the memory it does not touch goes back to the system
    Q_INVOKABLE void rest();
    // rest() a few seconds from now, unless the window comes back first
    Q_INVOKABLE void restSoon(bool on);
    // The system's own file dialogs. filter is "label|pattern|label|pattern",
    // e.g. "JSON (*.json)|*.json". Paths come back with forward slashes; an
    // empty answer means the dialog was cancelled.
    Q_INVOKABLE QStringList pickFiles(const QString &title, const QString &filter, bool many);
    Q_INVOKABLE QString pickSave(const QString &title, const QString &filter, const QString &name, const QString &suffix);

signals:
    void sampled();
    void uiScaleWantedChanged();

private:
    explicit AppInfo(QObject *parent = nullptr);
    void onFrame();
    void sample();

    QQuickWindow *m_window = nullptr;
    class QTimer *m_restTimer = nullptr;
    class QTimer *m_trimTimer = nullptr;
    QElapsedTimer m_clock;
    QMutex m_frameMutex;
    double m_refresh = 60;
    int m_dropped = 0;
    std::array<float, 240> m_frames{};
    int m_count = 0;
    int m_next = 0;
    qint64 m_last = 0;
    qint64 m_processStart = 0;
    bool m_sampling = false;
    QString m_api;
    QString m_mono;
    QString m_ui;
    bool m_mock = false;
    bool m_probing = false;
    mutable QString m_probeClipboard;
    QString m_installDir;
    int m_scale = 100, m_scaleMax = 200, m_scaleWanted = 100;
    double m_weightScale = 1.0;
    QString m_textRendering = QStringLiteral("qt");
    double m_p95 = 0, m_avg = 0, m_private = 0, m_working = 0;
    int m_fps = 0, m_firstFrame = -1, m_framesThisSecond = 0;
};
