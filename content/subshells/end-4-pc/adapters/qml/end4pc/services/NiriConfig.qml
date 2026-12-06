pragma Singleton
import QtQuick
import Quickshell

// Compositor config is Ryoku's. The option tree keeps upstream's shape and
// defaults so the settings page binds and edits it, but it lives in memory
// only: no settings file, no generated fragments, no include lines.
Singleton {
    id: root

    readonly property QtObject options: QtObject {
        property QtObject layout: QtObject {
            property int gaps: 3
            property string centerFocusedColumn: "on-overflow"
            property real defaultColumnWidth: 0.5
        }

        property QtObject decoration: QtObject {
            property int rounding: 12
            property QtObject border: QtObject {
                property bool enable: true
                property int width: 1
            }
            property QtObject focusRing: QtObject {
                property bool enable: true
                property int width: 2
            }
            property QtObject shadow: QtObject {
                property bool enable: false
                property int softness: 30
                property int spread: 5
            }
            property QtObject blur: QtObject {
                property bool enable: true
                property int passes: 3
                property real offset: 3.0
                property real noise: 0.02
                property real saturation: 1.2
            }
        }

        property QtObject input: QtObject {
            property string kbLayout: "us"
            property bool numlock: false
            property int repeatDelay: 600
            property int repeatRate: 25
            property bool focusFollowsMouse: false
            property QtObject touchpad: QtObject {
                property bool tap: true
                property bool naturalScroll: true
                property bool disableWhileTyping: false
                property real scrollFactor: 1.0
                property real accelSpeed: 0.0
            }
            property QtObject mouse: QtObject {
                property bool naturalScroll: false
                property real accelSpeed: 0.0
            }
        }

        property QtObject animations: QtObject {
            property bool enable: true
            property real slowdown: 1.0
        }

        property QtObject cursor: QtObject {
            property string theme: ""
            property int size: 24
            property bool hideWhenTyping: false
        }

        property list<var> autostart: []
        property list<var> bindOverrides: []
    }

    property bool ready: true
    property int readWriteDelay: 150

    readonly property string qssettingsDir: ""
    readonly property string settingsPath: ""
    readonly property string shellKdlPath: ""
    readonly property string outputsKdlPath: ""
    readonly property string autostartKdlPath: ""
    readonly property string bindsKdlPath: ""
    readonly property string includeLines: ""
    readonly property string generatedHeader: ""

    function generateShellKdl() {
    }

    function generateAutostartKdl() {
    }

    function generateBindsKdl() {
    }

    function generateOutputsKdl(monitors) {
    }

    function kdlEscape(str) {
        return String(str).replace(/\\/g, "\\\\").replace(/"/g, '\\"')
    }
}
