#include "nodemodel.h"

#include <QHash>
#include <QRandomGenerator>
#include <QSet>
#include <QTimer>

NodeModel::NodeModel(QObject *parent) : QAbstractListModel(parent) {}

int NodeModel::rowCount(const QModelIndex &parent) const
{
    return parent.isValid() ? 0 : int(m_nodes.size());
}

QVariant NodeModel::data(const QModelIndex &index, int role) const
{
    if (index.row() < 0 || index.row() >= m_nodes.size())
        return {};
    const Node &n = m_nodes[index.row()];
    switch (role) {
    case IdRole: return double(n.id);
    case NameRole: return n.name;
    case TypeRole: return n.type;
    case ServerRole: return n.server;
    case LatencyRole: return n.latency;
    case CountryRole: return n.country;
    case SelectedRole: return index.row() == m_selected;
    case CheckedRole: return n.checked;
    case SpeedRole: return double(n.speed);
    case BusyRole: return n.busy;
    case NicRole: return n.nic;
    case TrafficRole: return n.traffic;
    case TransportRole: return n.transport;
    case KindRole: return n.kind;
    case NoteRole: return n.note;
    case SpecialRole: return n.special;
    case RouteRole: return n.route;
    case HostRole: return n.host;
    case RiskRole: return n.risk;
    case FavoriteRole: return n.favorite;
    case GoneRole: return n.gone;
    case TagRole: return n.tag;
    case PortRole: return n.port;
    // (of a lookup for the kind of address that is asked for now, see exitFamily)
    case ExitRole: return n.exitFamily == m_exitFamily ? n.exit : QString();
    case ExitCountryRole: return n.exitFamily == m_exitFamily ? n.exitCountry : QString();
    case ExitNoteRole: return n.exitFamily == m_exitFamily ? n.exitNote : QString();
    }
    return {};
}

QHash<int, QByteArray> NodeModel::roleNames() const
{
    return {
        {IdRole, "nodeId"}, {NameRole, "name"}, {TypeRole, "type"}, {ServerRole, "server"},
        {LatencyRole, "latency"}, {CountryRole, "country"}, {SelectedRole, "selected"}, {CheckedRole, "checked"},
        {SpeedRole, "speed"}, {BusyRole, "busy"}, {NicRole, "nic"},
        {TrafficRole, "traffic"}, {TransportRole, "transport"}, {KindRole, "kind"}, {NoteRole, "note"},
        {SpecialRole, "special"}, {RouteRole, "route"}, {HostRole, "host"}, {RiskRole, "risk"},
        {FavoriteRole, "favorite"}, {GoneRole, "gone"}, {TagRole, "tag"},
        {PortRole, "port"}, {ExitRole, "exit"}, {ExitCountryRole, "exitCountry"}, {ExitNoteRole, "exitNote"},
    };
}

void NodeModel::setSelected(int row)
{
    if (row == m_selected || row < 0 || row >= m_nodes.size())
        return;
    const int old = m_selected;
    m_selected = row;
    emit dataChanged(index(old), index(old), {SelectedRole});
    emit dataChanged(index(row), index(row), {SelectedRole});
    emit selectedChanged();
}

void NodeModel::fill(int n)
{
    static const struct { const char *code; const char *city; } places[] = {
        {"JP", "Tokyo"}, {"HK", "Hong Kong"}, {"SG", "Singapore"}, {"US", "Los Angeles"},
        {"TW", "Taipei"}, {"KR", "Seoul"}, {"DE", "Frankfurt"}, {"GB", "London"},
    };
    static const char *types[] = {"VLESS", "Trojan", "Hysteria2", "Shadowsocks", "TUIC", "VMess"};
    QRandomGenerator rng(7);
    beginResetModel();
    m_nodes.clear();
    m_nodes.reserve(n);
    for (int i = 0; i < n; ++i) {
        const auto &p = places[i % 8];
        Node node;
        node.id = i + 1;
        node.name = QStringLiteral("%1 %2").arg(QLatin1String(p.city)).arg(i / 8 + 1, 2, 10, QLatin1Char('0'));
        node.type = QLatin1String(types[rng.bounded(6)]);
        node.country = QLatin1String(p.code);
        // documentation address ranges only
        node.server = QStringLiteral("node%1.example.net:%2").arg(i + 1).arg(rng.bounded(2) ? 443 : 8443);
        const int roll = rng.bounded(100);
        node.latency = roll < 6 ? -1 : roll < 12 ? 0 : 30 + rng.bounded(520);
        if (i % 3 == 0 && node.latency > 0)
            node.speed = qint64(2 + rng.bounded(60)) * 512 * 1024;
        static const char *const adds[] = {"Reality", "WS · TLS", "", "TLS", "", "gRPC · TLS"};
        node.transport = QString::fromUtf8(adds[i % 6]);
        node.traffic = double(rng.bounded(6000)) * 1024 * 1024 * 8;
        if (node.latency != 0)
            node.kind = QStringLiteral("URL");
        node.host = node.server.section(u':', 0, 0);
        m_nodes.append(node);
    }
    m_selected = 0;
    endResetModel();
    emit countChanged();
}

void NodeModel::retest()
{
    // 50 rows every 40 ms, as results arrive from the core in batches
    auto *timer = new QTimer(this);
    auto row = std::make_shared<int>(0);
    timer->setInterval(40);
    connect(timer, &QTimer::timeout, this, [this, timer, row] {
        const int from = *row;
        const int to = std::min(from + 50, int(m_nodes.size()));
        for (int i = from; i < to; ++i) {
            const int roll = QRandomGenerator::global()->bounded(100);
            m_nodes[i].latency = roll < 6 ? -1 : 30 + QRandomGenerator::global()->bounded(520);
        }
        if (to > from)
            emit dataChanged(index(from), index(to - 1), {LatencyRole});
        *row = to;
        if (to >= m_nodes.size())
            timer->deleteLater();
    });
    timer->start();
}

void NodeModel::setProfiles(const QVariantList &profiles, double selectedId)
{
    static const QHash<QString, QString> types = {
        {"shadowsocks", "Shadowsocks"}, {"vmess", "VMess"}, {"vless", "VLESS"}, {"trojan", "Trojan"}, {"hysteria2", "Hysteria2"},
        {"hysteria", "Hysteria"}, {"tuic", "TUIC"}, {"anytls", "AnyTLS"}, {"socks", "SOCKS"}, {"http", "HTTP"},
        {"wireguard", "WireGuard"}, {"ssh", "SSH"}, {"shadowtls", "ShadowTLS"}, {"naive", "NaiveProxy"}, {"chain", QStringLiteral("链式")},
        {"snell", "Snell"}, {"mieru", "Mieru"}, {"juicity", "Juicity"}, {"trusttunnel", "TrustTunnel"},
        {"masque-client", "MASQUE"}, {"openvpn-client", "OpenVPN"},
    };
    // rows stay ticked across a reload (a test result, a new order)
    QSet<qint64> ticked;
    for (const Node &n : std::as_const(m_nodes))
        if (n.checked)
            ticked.insert(n.id);
    QList<Node> next;
    next.reserve(profiles.size());
    int selected = -1, checkedCount = 0;
    for (const QVariant &v : profiles) {
        const QVariantMap p = v.toMap();
        const QVariantMap ob = p.value("outbound").toMap();
        Node node;
        node.id = p.value("id").toLongLong();
        node.name = p.value("shown").toString().isEmpty() ? p.value("name").toString() : p.value("shown").toString();
        node.type = types.value(p.value("type").toString(), p.value("type").toString());
        // AmneziaWG is a WireGuard node with its own settings (3.1.1)
        if (p.value("type").toString() == u"wireguard" && !ob.value("amnezia").toMap().isEmpty())
            node.type = QStringLiteral("AmneziaWG");
        // "flag" is what the list shows (the session works it out); "country" what was detected
        node.country = p.contains("flag") ? p.value("flag").toString() : p.value("country").toString();
        node.latency = p.value("latency").toInt();
        node.nic = p.value("interface").toString();
        node.traffic = p.value("upload").toDouble() + p.value("download").toDouble();
        // worked out by the session (Session.loadProfiles), as "flag" and "shown" are
        node.transport = p.value("transport").toString();
        node.special = p.value("special").toInt();
        node.route = p.value("route").toString();
        node.kind = p.value("latencyKind").toString().toUpper();
        node.note = p.value("latencyError").toString();
        node.host = ob.value("server").toString();
        node.risk = p.value("risk").toStringList().join(u',');
        node.favorite = p.value("favorite").toBool();
        node.gone = p.value("gone").toBool();
        node.tag = p.value("tag").toString(); // (worked out by the page)
        QString host = ob.value("server").toString();
        QString port = ob.value("server_port").toString();
        // an OpenVPN node made from a profile with several servers has them in a list: the first one is shown
        const QVariantList more = ob.value("servers").toList();
        if (host.isEmpty() && !more.isEmpty()) {
            const QVariantMap first = more.first().toMap();
            host = first.value("server").toString();
            port = first.value("server_port").toString();
            node.host = host;
        }
        // a WireGuard node (AmneziaWG too) has its servers as peers: the first one is shown
        const QVariantList peers = ob.value("peers").toList();
        if (host.isEmpty() && !peers.isEmpty()) {
            const QVariantMap first = peers.first().toMap();
            host = first.value("address").toString();
            port = first.value("port").toString();
            node.host = host;
        }
        if (!host.isEmpty())
            node.server = (host.contains(u':') ? u'[' + host + u']' : host) + (port.isEmpty() ? QString() : u':' + port);
        node.port = port.toInt();
        // Where its traffic leaves: what 查出口 IP found, with the kind of address it asked
        // for. (Until 3.1.1 the address a URL test saw for the country stood in when no
        // lookup had been made: that one is of whatever kind the node happened to use.)
        node.exit = p.value("exitIp").toString();
        node.exitCountry = p.value("exitCountry").toString();
        node.exitNote = p.value("exitError").toString();
        node.exitFamily = p.value("exitFamily").toString();
        if (node.id == qint64(selectedId))
            selected = int(next.size());
        if (ticked.contains(node.id)) {
            node.checked = true;
            ++checkedCount;
        }
        next.append(node);
    }
    // The same nodes in the same order (a test result, an edit, an update
    // that changed nothing of the list): the rows are told what changed and
    // the view stays where it is. A model made anew sends every view back to
    // its top, which is where the list jumped to after each test (3.1.0).
    bool same = next.size() == m_nodes.size();
    for (int i = 0; same && i < next.size(); ++i)
        same = next[i].id == m_nodes[i].id;
    if (same) {
        for (int i = 0; i < next.size(); ++i) {
            // (what is measured right now, and the speeds, which setSpeeds brings, stay)
            next[i].busy = m_nodes[i].busy;
            next[i].speed = m_nodes[i].speed;
        }
        const bool selectedMoved = m_selected != selected;
        m_nodes = next;
        m_selected = selected;
        m_checkedCount = checkedCount;
        if (!m_nodes.isEmpty())
            emit dataChanged(index(0), index(int(m_nodes.size()) - 1));
        if (selectedMoved)
            emit selectedChanged();
        emit checkedChanged();
        return;
    }
    beginResetModel();
    m_nodes = next;
    m_selected = selected;
    m_checkedCount = checkedCount;
    m_anchor = -1;
    endResetModel();
    emit countChanged();
    emit selectedChanged();
    emit checkedChanged();
}

int NodeModel::rowOf(qint64 id) const
{
    for (int i = 0; i < m_nodes.size(); ++i)
        if (m_nodes[i].id == id)
            return i;
    return -1;
}

void NodeModel::setLatency(double id, int latency)
{
    const int i = rowOf(qint64(id));
    if (i < 0)
        return;
    m_nodes[i].latency = latency;
    m_nodes[i].busy = 0;
    emit dataChanged(index(i), index(i), {LatencyRole, BusyRole});
}

void NodeModel::setResult(double id, int latency, const QString &kind, const QString &note)
{
    const int i = rowOf(qint64(id));
    if (i < 0)
        return;
    m_nodes[i].latency = latency;
    if (!kind.isEmpty())
        m_nodes[i].kind = kind.toUpper();
    m_nodes[i].note = note;
    m_nodes[i].busy = 0;
    emit dataChanged(index(i), index(i), {LatencyRole, KindRole, NoteRole, BusyRole});
}

void NodeModel::setSpeed(double id, double speed)
{
    const int i = rowOf(qint64(id));
    if (i < 0 || m_nodes[i].speed == qint64(speed))
        return;
    m_nodes[i].speed = qint64(speed);
    emit dataChanged(index(i), index(i), {SpeedRole});
}

void NodeModel::setSpeeds(const QVariantList &results)
{
    QHash<qint64, int> rows;
    rows.reserve(m_nodes.size());
    for (int i = 0; i < m_nodes.size(); ++i)
        rows.insert(m_nodes[i].id, i);
    for (const QVariant &v : results) {
        const QVariantMap r = v.toMap();
        const int i = rows.value(r.value("id").toLongLong(), -1);
        if (i < 0)
            continue;
        const qint64 speed = r.value("speed").toLongLong();
        m_nodes[i].speed = speed > 0 ? speed : -1;
        emit dataChanged(index(i), index(i), {SpeedRole});
    }
}

void NodeModel::setExit(double id, const QString &ip, const QString &country, const QString &note)
{
    const int i = rowOf(qint64(id));
    if (i < 0)
        return;
    m_nodes[i].exit = ip;
    m_nodes[i].exitCountry = country;
    m_nodes[i].exitNote = note;
    // (a lookup asks for the kind that is set)
    m_nodes[i].exitFamily = m_exitFamily;
    emit dataChanged(index(i), index(i), {ExitRole, ExitCountryRole, ExitNoteRole});
}

void NodeModel::setExitFamily(const QString &family)
{
    if (family == m_exitFamily)
        return;
    m_exitFamily = family;
    if (!m_nodes.isEmpty())
        emit dataChanged(index(0), index(int(m_nodes.size()) - 1), {ExitRole, ExitCountryRole, ExitNoteRole});
    emit exitFamilyChanged();
}

void NodeModel::setBusy(double id, int busy)
{
    if (id == 0) {
        for (int i = 0; i < m_nodes.size(); ++i) {
            if (m_nodes[i].busy) {
                m_nodes[i].busy = 0;
                emit dataChanged(index(i), index(i), {BusyRole});
            }
        }
        return;
    }
    const int i = rowOf(qint64(id));
    if (i < 0 || m_nodes[i].busy == busy)
        return;
    m_nodes[i].busy = busy;
    emit dataChanged(index(i), index(i), {BusyRole});
}

void NodeModel::setSelectedId(double id)
{
    int row = -1;
    for (int i = 0; i < m_nodes.size(); ++i) {
        if (m_nodes[i].id == qint64(id)) {
            row = i;
            break;
        }
    }
    if (row == m_selected)
        return;
    const int old = m_selected;
    m_selected = row;
    if (old >= 0 && old < m_nodes.size())
        emit dataChanged(index(old), index(old), {SelectedRole});
    if (row >= 0)
        emit dataChanged(index(row), index(row), {SelectedRole});
    emit selectedChanged();
}

double NodeModel::idAt(int row) const
{
    return row >= 0 && row < m_nodes.size() ? double(m_nodes[row].id) : 0;
}

void NodeModel::move(int from, int to)
{
    if (from < 0 || from >= m_nodes.size() || to < 0 || to >= m_nodes.size() || from == to)
        return;
    beginMoveRows({}, from, from, {}, to > from ? to + 1 : to);
    m_nodes.move(from, to);
    endMoveRows();
    const auto follow = [=](int row) { return row == from ? to : from < row && row <= to ? row - 1 : to <= row && row < from ? row + 1 : row; };
    if (m_selected >= 0) {
        m_selected = follow(m_selected);
        emit selectedChanged();
    }
    if (m_anchor >= 0)
        m_anchor = follow(m_anchor);
}

void NodeModel::toggleChecked(int row)
{
    if (row < 0 || row >= m_nodes.size())
        return;
    m_nodes[row].checked = !m_nodes[row].checked;
    m_checkedCount += m_nodes[row].checked ? 1 : -1;
    m_anchor = row;
    emit dataChanged(index(row), index(row), {CheckedRole});
    emit checkedChanged();
}

void NodeModel::checkRange(int row)
{
    if (row < 0 || row >= m_nodes.size())
        return;
    const int from = m_anchor < 0 ? row : std::min(m_anchor, row);
    const int to = m_anchor < 0 ? row : std::max(m_anchor, row);
    for (int i = from; i <= to; ++i) {
        if (!m_nodes[i].checked) {
            m_nodes[i].checked = true;
            ++m_checkedCount;
        }
    }
    emit dataChanged(index(from), index(to), {CheckedRole});
    emit checkedChanged();
}

void NodeModel::setAnchor(int row)
{
    if (row >= 0 && row < m_nodes.size())
        m_anchor = row;
}

void NodeModel::checkAll()
{
    if (m_nodes.isEmpty())
        return;
    for (Node &n : m_nodes)
        n.checked = true;
    m_checkedCount = int(m_nodes.size());
    emit dataChanged(index(0), index(int(m_nodes.size()) - 1), {CheckedRole});
    emit checkedChanged();
}

void NodeModel::clearChecked()
{
    if (m_checkedCount == 0)
        return;
    for (Node &n : m_nodes)
        n.checked = false;
    m_checkedCount = 0;
    m_anchor = -1;
    emit dataChanged(index(0), index(int(m_nodes.size()) - 1), {CheckedRole});
    emit checkedChanged();
}

QVariantList NodeModel::checkedIds() const
{
    QVariantList ids;
    for (const Node &n : m_nodes)
        if (n.checked)
            ids.append(double(n.id));
    return ids;
}
