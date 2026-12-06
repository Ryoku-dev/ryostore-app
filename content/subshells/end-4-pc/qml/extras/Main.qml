import QtQuick
import Quickshell
import shell.services as Ryoku
import "../ryoku"

// The parts of end-4-PC that only the complete subshell brings: the left
// sidebar (AI chat, translator, anime, football), media controls, the overlay
// widgets, the on-screen keyboard, screen corners, the screen frame, the desktop
// menu, the drop shelf and the settings window. Each draws its own windows on
// every output, so only the primary output's entry acquires them.
Item {
    id: root
    required property var modelData
    readonly property bool primary: Ryoku.Screens.uniqueByName(Quickshell.screens)[0]?.name === modelData?.name

    Component.onCompleted: if (root.primary) Panels.acquire("extras", {
        sidebarLeft: Qt.resolvedUrl("../end4pc/modules/ii/sidebarLeft/SidebarLeft.qml"),
        mediaControls: Qt.resolvedUrl("../end4pc/modules/ii/mediaControls/MediaControls.qml"),
        onScreenKeyboard: Qt.resolvedUrl("../end4pc/modules/ii/onScreenKeyboard/OnScreenKeyboard.qml"),
        overlay: Qt.resolvedUrl("../end4pc/modules/ii/overlay/Overlay.qml"),
        screenCorners: Qt.resolvedUrl("../end4pc/modules/ii/screenCorners/ScreenCorners.qml"),
        settings: Qt.resolvedUrl("../end4pc/modules/ii/settings/Settings.qml"),
        desktopMenu: Qt.resolvedUrl("../end4pc/modules/ii/desktopMenu/DesktopMenu.qml"),
        dropShelf: Qt.resolvedUrl("../end4pc/modules/ii/dropover/DropShelfPanel.qml"),
        frame: Qt.resolvedUrl("../end4pc/modules/ii/frame/ScreenFrame.qml")
    })
    Component.onDestruction: if (root.primary) Panels.release("extras")
}
