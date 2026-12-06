import QtQuick

// Ryoku adapter for Ambxst's TmuxTab. 0xta does not carry the tmux session
// manager (excluded in data/upstream/integration.json), but upstream's
// LauncherView still imports this folder and keeps its prefix tab. Landing on
// the tab hands straight back to the app launcher with the typed prefix kept,
// exactly as a backspace on the empty tab does upstream.
Item {
    id: root

    property string prefixIcon: ""
    property int leftPanelWidth: 0
    property string searchText: ""

    signal backspaceOnEmpty

    function focusSearchInput() {
    }

    function handBack() {
        if (root.visible)
            Qt.callLater(root.backspaceOnEmpty);
    }

    onVisibleChanged: root.handBack()
    Component.onCompleted: root.handBack()
}
