import QtQuick
import NextBox

// 日志与诊断: what is logged and kept, and the tools for finding out what is
// wrong — one page instead of two short ones.
Column {
    id: root
    spacing: 14
    function probe(what) { for (var i = 0; i < children.length; i++) if (children[i].probe) children[i].probe(what) }
    LogSection { width: parent.width }
    DiagSection { width: parent.width }
}
