import QtQuick
import Quickshell
import stage as Stage
import "../ryoku"
import "../modules/common"
import ".."
import "../modules/ii/dynamicIsland/core"

// The parts of ii that only the complete subshell brings, with upstream's own
// conditions: the dynamic island, the left sidebar (AI chat, translator, anime,
// phone and the other policies), the media controls, the screen corners,
// the overlay and Edit Mode's chrome. Every other part is its own Ryoku
// component (see item.toml).
Scope {
    id: root

    property var modelData: null

    PanelClaim {
        name: "dynamicIsland"
        path: "modules/ii/dynamicIsland/DynamicIsland.qml"
        active: PanelHost.booted && IslandPolicy.enabled
    }
    PanelClaim {
        name: "sidebarPolicies"
        path: "modules/ii/sidebarPolicies/SidebarPolicies.qml"
        active: PanelHost.booted && GlobalStates.policiesEnabled && (!GlobalStates.connectModeActive || GlobalStates.connectSidebarsSeparate)
    }
    PanelClaim {
        name: "mediaControls"
        path: "modules/ii/mediaControls/MediaControls.qml"
    }
    PanelClaim {
        name: "screenCorners"
        path: "modules/ii/screenCorners/ScreenCorners.qml"
        active: PanelHost.booted && (Config.options.appearance.fakeScreenRounding !== 0 || Config.options.sidebar.cornerOpen.enable)
    }
    PanelClaim {
        name: "overlay"
        path: "modules/ii/overlay/Overlay.qml"
    }

    // Edit Mode's chrome, which upstream's family mounts beside the background.
    // Held only while the mode is on or on its way out: the chrome and its
    // surface (~40 files) are created on `editMode open` (or the editModeToggle
    // shortcut) and destroyed once the exit has finished.
    PanelClaim {
        name: "editModeChrome"
        path: "modules/ii/editMode/EditModeChrome.qml"
        active: PanelHost.booted && (GlobalStates.editMode || GlobalStates.editProgress > 0)
    }

    // ii's Edit Mode and Ryoku's Stage Editor are two chromes framing the same
    // desktop: the one asked for last takes the screen and the other closes.
    Connections {
        target: PanelHost.booted ? GlobalStates : null
        function onEditModeOpening() {
            if (Stage.GlobalStates.editMode)
                Stage.GlobalStates.closeEditMode();
        }
    }
    Connections {
        target: PanelHost.booted ? Stage.GlobalStates : null
        function onEditModeChanged() {
            if (Stage.GlobalStates.editMode && GlobalStates.editMode)
                GlobalStates.closeEditMode();
        }
    }
}
