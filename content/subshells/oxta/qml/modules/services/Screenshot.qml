pragma Singleton

import QtQuick
import Quickshell
import shell.services as Ryoku
import Ryoku.Ui.Singletons as RyokuUi

/**
 * Ryoku adapter for Ambxst's Screenshot service. Upstream froze every output
 * through the ambxst daemon's wlr-screencopy and drew its own selection
 * window. In Ryoku the capture belongs to Ryoku Capture and its selection
 * overlays, and OCR, QR, Lens and the colour picker to Ryoku's own capture
 * commands; this service only hands each request over.
 */
Singleton {
    id: root

    // "normal" or a recognition mode the tools menu sets before opening: ocr, qr, lens.
    property string captureMode: "normal"
    readonly property string screenshotsDir: Ryoku.Capture.shotsDir

    // Kept for callers; Ryoku Capture needs no warm-up.
    function initialize() {
    }

    // Ambxst's region/window/screen selection mode -> Ryoku Capture's.
    readonly property var shootModes: ({ "region": "region", "window": "window", "screen": "monitor" })
    // Ryoku's capture commands for the recognition modes.
    readonly property var commands: ({
        "ocr": ["ryoku-cmd-ocr"],
        "qr": ["ryoku-cmd-qr-scan"],
        "lens": ["ryoku-cmd-google-lens"]
    })

    function handOff(selectionMode) {
        const mode = root.captureMode;
        root.captureMode = "normal";
        const command = root.commands[mode];
        if (command) {
            Quickshell.execDetached(command);
            return;
        }
        Ryoku.Capture.shoot(root.shootModes[selectionMode] || "region");
    }

    function pickColor() {
        Quickshell.execDetached(["ryoku-cmd-color-picker"]);
    }

    signal windowListReady(var windows)
    signal monitorsListReady(var monitors)

    // Ambxst's record tool offsets a region by the focused monitor and lets a
    // click pick a window. Upstream read both from the daemon; here they come
    // from Ryoku's Wm facade (AxctlService): the windows on each monitor's
    // active workspace, in layout coordinates, when the compositor reports
    // window geometry (none otherwise, so no box is drawn in the wrong place).
    function fetchWindows() {
        const monitors = AxctlService.monitors.values || [];
        const active = monitors.map(m => m.activeWorkspace ? m.activeWorkspace.identity : "").filter(id => id !== "");
        const windows = RyokuUi.Wm.caps.windowGeometry !== true ? [] : (AxctlService.clients.values || []).filter(c =>
            !c.hidden && c.size[0] > 0 && c.size[1] > 0 && active.indexOf(c.workspace.identity) !== -1);
        Qt.callLater(() => {
            root.monitorsListReady(monitors);
            root.windowListReady(windows);
        });
    }
}
