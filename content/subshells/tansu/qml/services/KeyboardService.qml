pragma Singleton
import QtQuick
import Quickshell

// Ryoku adapter for upstream's KeyboardService (the shell's own on-screen
// keyboard). The keyboard itself is not part of Tansu on Ryoku (it typed through
// wtype), so it is never running and `available` is false: the bar's keyboard
// key and the Quick Panel's Keyboard tile have nothing to open.
Singleton {
    id: root

    readonly property bool available: false
    readonly property bool open: false
    readonly property bool running: false
    readonly property string targetMonitorName: ""

    function refresh() {
    }

    function show() {
    }

    function hide() {
    }

    function toggle() {
    }

    function send(argv) {
    }
}
