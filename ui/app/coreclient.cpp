#include "coreclient.h"

#include <QCoreApplication>
#include <QDateTime>
#include <QFileInfo>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QProcess>

#include <windows.h>
#include <sddl.h>

using namespace Qt::StringLiterals;

namespace {

// "\\.\pipe\NextBoxCore-<SID>": each Windows user has a core of their own
QString userPipe()
{
    QString sid;
    HANDLE token = nullptr;
    if (OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &token)) {
        DWORD size = 0;
        GetTokenInformation(token, TokenUser, nullptr, 0, &size);
        QByteArray buf(int(size), 0);
        if (GetTokenInformation(token, TokenUser, buf.data(), size, &size)) {
            LPWSTR text = nullptr;
            if (ConvertSidToStringSidW(reinterpret_cast<TOKEN_USER *>(buf.data())->User.Sid, &text)) {
                sid = QString::fromWCharArray(text);
                LocalFree(text);
            }
        }
        CloseHandle(token);
    }
    return uR"(\\.\pipe\NextBoxCore-)"_s + sid;
}

}

CoreClient *CoreClient::instance()
{
    static CoreClient *self = new CoreClient;
    return self;
}

CoreClient *CoreClient::create(QQmlEngine *, QJSEngine *)
{
    auto *self = instance();
    QJSEngine::setObjectOwnership(self, QJSEngine::CppOwnership);
    return self;
}

CoreClient::CoreClient(QObject *parent) : QObject(parent)
{
    connect(&m_socket, &QLocalSocket::readyRead, this, &CoreClient::onReadyRead);
    connect(&m_socket, &QLocalSocket::disconnected, this, &CoreClient::onDisconnected);
    connect(&m_socket, &QLocalSocket::errorOccurred, this, [this] {
        if (m_socket.state() == QLocalSocket::UnconnectedState && !m_connected)
            onDisconnected();
    });
    m_retry.setSingleShot(true);
    connect(&m_retry, &QTimer::timeout, this, &CoreClient::tryConnect);
}

void CoreClient::start(const QString &pipe, const QString &coreExe)
{
    m_pipe = pipe.isEmpty() ? userPipe() : pipe;
    m_coreExe = coreExe;
    tryConnect();
}

void CoreClient::tryConnect()
{
    if (m_socket.state() != QLocalSocket::UnconnectedState)
        return;
    ++m_attempts;
    m_greeted = false;
    m_socket.connectToServer(m_pipe, QIODevice::ReadWrite);
}

void CoreClient::setProblem(const QString &text)
{
    if (text == m_problem)
        return;
    m_problem = text;
    emit problemChanged();
}

// No core answers: start one (once), and keep trying. The first tries come
// quickly, while a core that was just started opens its pipe.
void CoreClient::onDisconnected()
{
    const bool was = m_connected;
    if (was) {
        m_connected = false;
        m_attempts = 0;
        emit connectedChanged();
        failPending(u"与 NextBox 内核的连接已断开"_s);
    }
    m_socket.abort();
    if (!m_started && !m_coreExe.isEmpty() && (was || m_attempts >= 1)) {
        m_started = true;
        if (!QFileInfo::exists(m_coreExe))
            setProblem(u"找不到内核程序：%1"_s.arg(m_coreExe));
        else if (!QProcess::startDetached(m_coreExe, QStringList{u"--no-window"_s} + m_coreArgs, QFileInfo(m_coreExe).absolutePath()))
            setProblem(u"无法启动内核程序：%1"_s.arg(m_coreExe));
    } else if (m_attempts > 40 && m_problem.isEmpty()) {
        setProblem(u"内核没有响应"_s);
    }
    // a core that went away may be started again after a while
    if (was)
        m_started = false;
    m_retry.start(m_attempts < 40 ? 100 : 1500);
}

void CoreClient::failPending(const QString &message)
{
    const auto ids = m_pending.keys();
    m_pending.clear();
    for (int id : ids)
        emit replied(id, QVariant(), {{u"code"_s, u"NB-IPC-010"_s}, {u"message"_s, message}});
}

int CoreClient::call(const QString &method, const QVariantList &params)
{
    const int id = ++m_next;
    if (!m_connected) {
        // answered on the next turn of the event loop, like any other call
        QTimer::singleShot(0, this, [this, id] {
            emit replied(id, QVariant(), {{u"code"_s, u"NB-IPC-010"_s}, {u"message"_s, u"尚未连接到 NextBox 内核"_s}});
        });
        return id;
    }
    m_pending.insert(id, {method, QDateTime::currentMSecsSinceEpoch()});
    const QJsonObject message{{u"id"_s, id}, {u"method"_s, method}, {u"params"_s, QJsonArray::fromVariantList(params)}};
    m_socket.write(QJsonDocument(message).toJson(QJsonDocument::Compact) + '\n');
    return id;
}

void CoreClient::onReadyRead()
{
    while (m_socket.canReadLine())
        handle(m_socket.readLine());
}

void CoreClient::handle(const QByteArray &line)
{
    const QJsonObject message = QJsonDocument::fromJson(line).object();
    if (!m_greeted) {
        const QJsonObject hello = message.value(u"hello"_s).toObject();
        if (hello.isEmpty())
            return;
        m_greeted = true;
        if (hello.value(u"protocol"_s).toInt() != Protocol) {
            setProblem(u"界面和内核的版本不一致，请退出并重新启动 NextBox 以完成更新"_s);
            m_socket.abort();
            return;
        }
        m_version = hello.value(u"version"_s).toString();
        m_connected = true;
        m_attempts = 0;
        setProblem({});
        emit connectedChanged();
        return;
    }
    if (const QString name = message.value(u"event"_s).toString(); !name.isEmpty()) {
        emit event(name, message.value(u"data"_s).toVariant());
        return;
    }
    const int id = message.value(u"id"_s).toInt();
    const auto sent = m_pending.take(id);
    if (!sent.first.isEmpty()) {
        m_lastCall = sent.first;
        m_lastMs = int(QDateTime::currentMSecsSinceEpoch() - sent.second);
        emit called();
    }
    emit replied(id, message.value(u"result"_s).toVariant(), message.value(u"error"_s).toObject().toVariantMap());
}
