import QtQuick
import Quickshell

// Ryoku adapter for Ambxst's AssistantSidebar. Ryoku Ask hosts the assistant
// (GlobalStates.toggleAssistant opens it), so inside the unified panel this
// keeps only the contract the panel reads: never active, wanting no focus,
// with an empty hit box, so the panel's mask and margins stay as upstream's.
Item {
    id: root

    required property var targetScreen
    readonly property bool active: false
    property bool wantsFocus: false

    visible: false
    width: 0
    height: 0

    readonly property Item hitbox: Item {
        visible: false
        width: 0
        height: 0
    }
}
