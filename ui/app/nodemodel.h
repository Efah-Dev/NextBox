// The node list as a C++ model: the view creates delegates only for the rows
// on screen, so its cost does not grow with the number of nodes. In the
// prototype the rows are generated; later they come from the core.
#pragma once

#include <QAbstractListModel>
#include <QQmlEngine>
#include <QString>
#include <QVector>

class NodeModel : public QAbstractListModel {
    Q_OBJECT
    QML_ELEMENT
    Q_PROPERTY(int count READ count NOTIFY countChanged)
    Q_PROPERTY(int selected READ selected WRITE setSelected NOTIFY selectedChanged)
    // how many rows are ticked (multi-select)
    Q_PROPERTY(int checkedCount READ checkedCount NOTIFY checkedChanged)
    // Which kind of address 查出口 IP asks for (the setting exitFamily: "", "4" or "6"). A
    // node shows the exit that was found for this kind only: one looked up while another
    // kind was asked for is not an answer to what is asked now.
    Q_PROPERTY(QString exitFamily READ exitFamily WRITE setExitFamily NOTIFY exitFamilyChanged)

public:
    enum Role { IdRole = Qt::UserRole + 1, NameRole, TypeRole, ServerRole, LatencyRole, CountryRole, SelectedRole, CheckedRole, SpeedRole, BusyRole, NicRole,
                TrafficRole, TransportRole, KindRole, NoteRole, SpecialRole, RouteRole, HostRole, RiskRole,
                FavoriteRole, GoneRole, TagRole, PortRole, ExitRole, ExitCountryRole, ExitNoteRole };

    explicit NodeModel(QObject *parent = nullptr);

    int rowCount(const QModelIndex &parent = {}) const override;
    QVariant data(const QModelIndex &index, int role) const override;
    QHash<int, QByteArray> roleNames() const override;

    int count() const { return int(m_nodes.size()); }
    int selected() const { return m_selected; }
    void setSelected(int row);
    QString exitFamily() const { return m_exitFamily; }
    void setExitFamily(const QString &family);

    Q_INVOKABLE void fill(int n);
    // The nodes of a group, as the core gives them (GetProfiles), and the one in use.
    Q_INVOKABLE void setProfiles(const QVariantList &profiles, double selectedId);
    // One node's new test result: only its row changes.
    Q_INVOKABLE void setLatency(double id, int latency);
    // A test result with how it was measured ("tcp" / "url") and what went wrong.
    Q_INVOKABLE void setResult(double id, int latency, const QString &kind, const QString &note);
    // The download speed of a node (bytes per second; 0 = none, -1 = failed), and of many at once.
    Q_INVOKABLE void setSpeed(double id, double speed);
    Q_INVOKABLE void setSpeeds(const QVariantList &results);
    // Where a node's traffic leaves, as a lookup found it (note: why it found nothing).
    Q_INVOKABLE void setExit(double id, const QString &ip, const QString &country, const QString &note);
    // A node is being tested (1 = latency, 2 = download speed, 3 / 4 = waiting for one of them, 5 = its exit is looked up, 0 = no longer); id 0 clears all.
    Q_INVOKABLE void setBusy(double id, int busy);
    Q_INVOKABLE void setSelectedId(double id);
    Q_INVOKABLE double idAt(int row) const;
    // A row dragged to another place: it is shown there at once (the core's
    // own list follows and says the same). "to" is the row it is afterwards.
    Q_INVOKABLE void move(int from, int to);
    // Multi-select: Ctrl+click ticks one row, Shift+click the rows from the last one ticked.
    int checkedCount() const { return m_checkedCount; }
    Q_INVOKABLE void toggleChecked(int row);
    Q_INVOKABLE void checkRange(int row);
    // A plain click on a row: a Shift+click after it starts there, as after a tick.
    Q_INVOKABLE void setAnchor(int row);
    Q_INVOKABLE void checkAll();
    Q_INVOKABLE void clearChecked();
    Q_INVOKABLE QVariantList checkedIds() const;
    // A latency test in the prototype: every row gets a new figure, in batches.
    Q_INVOKABLE void retest();

signals:
    void countChanged();
    void selectedChanged();
    void checkedChanged();
    void exitFamilyChanged();

private:
    struct Node {
        qint64 id = 0;
        QString name, type, server, country;
        int port = 0;                         // of its server; 0 = none
        QString exit, exitCountry, exitNote;  // the address its traffic leaves from, its country, or why none was found
        QString exitFamily;                   // the kind of address that lookup asked for ("", "4", "6")
        int latency = 0; // ms; 0 = not tested, -1 = failed
        qint64 speed = 0; // bytes per second; 0 = not tested, -1 = failed
        int busy = 0;     // 1 = its latency, 2 = its download speed is being measured
        QString nic;      // the adapter it connects from, "" = the default one
        double traffic = 0; // bytes that went through it, all time
        QString transport;  // "WS · TLS", "Reality": what it adds to its protocol
        QString kind;       // how the latency was measured: "TCP" or "URL"
        QString note;       // why the last test failed
        int special = 0;    // 1 = chain proxy, 2 = an information entry of the subscription, 3 = a chain with a hop that is gone
        QString route;      // a chain's hops, or what is wrong with it
        QString host;       // the server alone, for copying
        QString risk;       // what its parameters make risky, the worst first: "plain", "insecure", "weak" ("insecure,weak"); "" = nothing
        bool favorite = false; // has the user's star
        bool gone = false;     // its subscription no longer lists it (kept as a favourite, or because it still works)
        QString tag;           // a word after the name: the link it came from, or its group in the list of all nodes
        bool checked = false;
    };
    QVector<Node> m_nodes;
    int rowOf(qint64 id) const;
    int m_selected = 0;
    int m_checkedCount = 0;
    QString m_exitFamily;
    int m_anchor = -1; // the row ticked or clicked last, where a Shift+click starts
};
