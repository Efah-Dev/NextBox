import QtQuick
import NextBox

// 备份与安全: backup and restore, the WebDAV copy of it, and how the node list
// is kept on disk — one page instead of three short ones.
Column {
    id: root
    spacing: 14
    function probe(what) { for (var i = 0; i < children.length; i++) if (children[i].probe) children[i].probe(what) }
    BackupSection { width: parent.width }
    WebdavSection { width: parent.width }
    SecuritySection { width: parent.width }
}
