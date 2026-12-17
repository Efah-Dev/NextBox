// 性能记录: what happens frame by frame, written to a file that can be sent
// along with a report of the interface not being smooth.
//
// While it records, every frame notes when it was shown and how long its
// stages took (synchronising with the interface thread, drawing, presenting),
// and the interface thread notes every step of the animations. Marks say what
// the user was doing. The file starts with what the measurements depend on:
// the screens and their refresh rates, the graphics adapter, the renderer and
// the settings in effect. Nothing in it identifies the user or their nodes.
#pragma once

#include <QElapsedTimer>
#include <QMutex>
#include <QObject>
#include <QQmlEngine>
#include <QVariantMap>
#include <vector>

class QQuickWindow;

class PerfRecorder : public QObject {
    Q_OBJECT
    QML_NAMED_ELEMENT(Perf)
    QML_SINGLETON
    Q_PROPERTY(bool recording READ recording NOTIFY recordingChanged)
    // the last recording in figures, for showing at once: see summarise()
    Q_PROPERTY(QVariantMap summary READ summary NOTIFY finished)
    Q_PROPERTY(QString lastFile READ lastFile NOTIFY finished)
    // the settings in effect and the ones chosen for the next start
    Q_PROPERTY(QVariantMap options READ options NOTIFY optionsChanged)
    Q_PROPERTY(QVariantMap active READ active CONSTANT)

public:
    static PerfRecorder *instance();
    static PerfRecorder *create(QQmlEngine *, QJSEngine *);

    // Read before the application object exists: what the user chose to try.
    static QVariantMap loadOptions(const QString &installDir);
    void setEnvironment(const QString &installDir, const QVariantMap &active);
    void attach(QQuickWindow *window);

    bool recording() const { return m_recording; }
    QVariantMap summary() const { return m_summary; }
    QString lastFile() const { return m_lastFile; }
    QVariantMap options() const { return m_options; }
    QVariantMap active() const { return m_active; }

    Q_INVOKABLE void start(const QString &label);
    Q_INVOKABLE void mark(const QString &text);
    // ends the recording and writes it; returns the file's path
    Q_INVOKABLE QString stop();
    Q_INVOKABLE void setOption(const QString &key, const QString &value);
    Q_INVOKABLE void resetOptions();
    Q_INVOKABLE void openFolder() const;

signals:
    void recordingChanged();
    void finished();
    void optionsChanged();

private:
    explicit PerfRecorder(QObject *parent = nullptr);
    QVariantMap describe() const;
    QVariantMap summarise() const;

    struct Frame {
        qint64 shown;                 // ns since the recording began
        float sync, render, present;  // ms
    };
    QQuickWindow *m_window = nullptr;
    QString m_installDir, m_label, m_lastFile;
    QVariantMap m_options, m_active, m_summary;
    bool m_recording = false;

    QMutex m_mutex;                   // the render thread writes, the interface thread reads at the end
    QElapsedTimer m_clock;
    std::vector<Frame> m_frames;
    std::vector<qint64> m_ticks;      // animation steps on the interface thread
    std::vector<std::pair<qint64, QString>> m_marks;
    qint64 m_syncAt = 0, m_syncDone = 0, m_renderAt = 0, m_renderDone = 0;
};
