import QtQuick
import Quickshell
import "../../../ryoku"
import "../../../modules/common"

// ii's bar on its own (Appearance > Bar). Upstream's family loads the horizontal
// bar or the vertical one by the bar's placement; each makes its own window on
// every allowed screen, so Ryoku hosts this entry once (frameHost "primary").
Scope {
    id: root

    property var modelData: null

    PanelClaim {
        name: "bar"
        path: "modules/ii/bar/Bar.qml"
        active: PanelHost.booted && !BarPlacement.vertical
    }
    PanelClaim {
        name: "verticalBar"
        path: "modules/ii/verticalBar/VerticalBar.qml"
        active: PanelHost.booted && BarPlacement.vertical
    }
}
