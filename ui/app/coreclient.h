// The interface's end of the pipe to the NextBox core process (see
// internal/ipc in the Go code): calls go out with a number, their answers
// come back under it, and events arrive whenever something changes.
//
// The interface starts the core when none is running, and connects again by
// itself when the connection is lost.
#pragma once

#include <QByteArray>
#include <QLocalSocket>
#include <QObject>
#include <QQmlEngine>
#include <QTimer>
#include <QVariant>

class CoreClient : public QObject {
    Q_OBJECT
    QML_NAMED_ELEMENT(Core)
    QML_SINGLETON

    // connected: the core answered with its hello and speaks our protocol
    Q_PROPERTY(bool connected READ connected NOTIFY connectedChanged)
    Q_PROPERTY(QString version READ version NOTIFY connectedChanged)
    // why there is no connection, for the page that says so ("" while trying)
    Q_PROPERTY(QString problem READ problem NOTIFY problemChanged)
    // the last call's round trip, for the debug overlay
    Q_PROPERTY(int lastCallMs READ lastCallMs NOTIFY called)
    Q_PROPERTY(QString lastCall READ lastCall NOTIFY called)

public:
    static constexpr int Protocol = 1;

    static CoreClient *instance();
    static CoreClient *create(QQmlEngine *, QJSEngine *);

    // pipe "" = the current user's; coreExe "" = never start one (tests, --pipe)
    void start(const QString &pipe, const QString &coreExe);
    // arguments passed on to a core this interface starts (after an update)
    void setCoreArgs(const QStringList &args) { m_coreArgs = args; }

    bool connected() const { return m_connected; }
    QString version() const { return m_version; }
    QString problem() const { return m_problem; }
    int lastCallMs() const { return m_lastMs; }
    QString lastCall() const { return m_lastCall; }

    // Sends a call and returns its number; replied() carries the answer.
    Q_INVOKABLE int call(const QString &method, const QVariantList &params);

signals:
    void connectedChanged();
    void problemChanged();
    void called();
    // error is empty for a success, else { code, message }
    void replied(int id, const QVariant &result, const QVariantMap &error);
    void event(const QString &name, const QVariant &data);

private:
    explicit CoreClient(QObject *parent = nullptr);
    void tryConnect();
    void onReadyRead();
    void onDisconnected();
    void handle(const QByteArray &line);
    void setProblem(const QString &text);
    void failPending(const QString &message);

    QLocalSocket m_socket;
    QTimer m_retry;
    QStringList m_coreArgs;
    QString m_pipe, m_coreExe, m_version, m_problem, m_lastCall;
    QHash<int, QPair<QString, qint64>> m_pending; // id → method, sent at (ms)
    int m_next = 0, m_lastMs = 0, m_attempts = 0;
    bool m_connected = false, m_greeted = false, m_started = false;
};
