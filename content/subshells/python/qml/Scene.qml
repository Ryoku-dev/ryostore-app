// Python is based on Serpantinum by ilyamiro, AGPL-3.0-or-later.
import QtQuick
import "."
import "polkit" as Policy

Item {
    property var modelData: null
    width: 0
    height: 0

    Component.onCompleted: Runtime.subshellUsers++
    Component.onDestruction: Qt.callLater(function() { Runtime.subshellUsers--; })

    Policy.PythonPolkit {}
    Loader {
        active: Config.getSetting("general", {}).quickactions !== false
        sourceComponent: Floating {}
    }
}
