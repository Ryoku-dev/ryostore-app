pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import Quickshell.Wayland
import Ryoku.Ui.Singletons
import shell.services as Platform
import shell.barkit as Bar
import "../../../Singletons"

Scope {
    id: root
    readonly property bool shown: root.open
    property bool open: false
    property string output: ""
    function show(mon) { output = mon || Wm.focusedOutput; open = true; }
    function hide() { open = false; }
    function toggle(mon) { if (shown) hide(); else show(mon); }
    function stateDump() { return ({shown: root.shown, query: content.query, resultCount: content.results.length}); }
    Component.onCompleted: Runtime.launcherUsers += 1
    Component.onDestruction: { root.open = false; Runtime.launcherUsers = Math.max(0, Runtime.launcherUsers - 1); }

    PanelWindow {
        screen: Quickshell.screens.find(s => s.name === root.output) || Quickshell.screens[0]
        visible: root.shown
        anchors.top: true
        margins.top: 18
        implicitWidth: 540
        implicitHeight: 480
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "ryoku-ricelin-launcher"
        WlrLayershell.keyboardFocus: root.shown ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None
        Bar.StyleRect {
            anchors.fill: parent
            radius: 18
            color: Platform.Theme.surface
            border.width: 1
            border.color: Platform.Theme.outlineVariant
            Content {
                id: content
                open: root.shown
                onRequestClose: root.hide()
            }
        }
    }
}
