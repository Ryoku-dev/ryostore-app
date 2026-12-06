pragma Singleton

import QtQuick
import Quickshell
import "../services"
import "../modules/common"
import ".."

// Holds the upstream panels ii's components share. Upstream's panel family
// loads each panel once (Overview, the dock, the session screen...); here a
// panel is created when the first Ryoku component that needs it loads and
// destroyed when the last one unloads, so selecting the launcher and the
// clipboard together still gives one Overview, and nothing stays alive once
// no ii part is selected.
//
// It also keeps ii's buttons working in a mixed desktop: when ii's bar asks
// for a panel whose ii component is not selected (the session screen, the
// overview, the sidebar...), the request goes to Ryoku's route, which opens
// whichever part the user chose.
Singleton {
    id: root

    property var instances: ({})
    property var counts: ({})
    property bool booted: false
    // The ii sidebar component is the open control menu.
    property bool iiSidebarOpen: false

    // Upstream's shell.qml first paint: Appearance gets the palette before a panel draws.
    // That first touch also builds ii's singleton graph; `booted` flips after it, so
    // what waits on it (the notification card) never starts that build itself.
    property bool _booting: false
    function boot() {
        if (root.booted || root._booting)
            return;
        root._booting = true;
        // Upstream waits 5 s, retrying every 1.5 s, before it believes a missing
        // config.json, because there the file is a dotfiles checkout a git pull can
        // briefly remove. Here the item's settings.json lives in ~/.config/ryoku
        // and is never swapped out, so a missing file is a first run: defaults are
        // written on the first failed read. Until Config is ready ii's bar draws
        // empty. Set as Config is created, before its first read can fail.
        Config.missingFileGracePeriod = 0;
        MaterialThemeLoader.reapplyTheme();
        root.booted = true;
        root.syncRecorder();
        deferredPanels.start();
    }

    // A cold start compiles ii's QML for the first time (about 10 s of CPU for the
    // whole desktop), and every panel claimed at once compiled together, so the bar
    // stayed empty until all of them had. What the desktop shows at once is created
    // first; the panels that only draw when opened (overview, cheatsheet, session
    // screen, wallpaper selector, overlay, media controls, the policies sidebar,
    // polkit) are held but created once the bar is in. A claim counts as held from
    // the start, so an early open request waits for its panel instead of bouncing.
    readonly property var shownAtOnce: ["bar", "verticalBar", "dock", "dynamicIsland", "screenCorners"]
    property bool panelsReleased: false
    property var pending: ({})
    Timer {
        id: deferredPanels
        interval: 1500
        onTriggered: {
            root.panelsReleased = true;
            const pending = root.pending;
            root.pending = ({});
            for (const name in pending) {
                if (root.held(name) && !root.instances[name])
                    root.create(name, pending[name].path, pending[name].props);
            }
        }
    }

    // `path` is relative to the item's qml/ folder, as upstream's shellPath() was to its root.
    function acquire(name, path, props) {
        root.boot();
        const counts = Object.assign({}, root.counts);
        counts[name] = (counts[name] ?? 0) + 1;
        root.counts = counts;
        if (root.instances[name])
            return root.instances[name];
        if (!root.panelsReleased && root.shownAtOnce.indexOf(name) === -1) {
            const pending = Object.assign({}, root.pending);
            pending[name] = { "path": path, "props": props };
            root.pending = pending;
            return null;
        }
        return root.create(name, path, props);
    }

    function create(name, path, props) {
        const component = Qt.createComponent(Qt.resolvedUrl("../" + path));
        if (component.status !== Component.Ready) {
            console.warn("ii-p3drovfx: " + name + " did not load: " + component.errorString());
            return null;
        }
        const instance = component.createObject(root, props ?? {});
        const instances = Object.assign({}, root.instances);
        instances[name] = instance;
        root.instances = instances;
        return instance;
    }

    function release(name) {
        const counts = Object.assign({}, root.counts);
        counts[name] = Math.max(0, (counts[name] ?? 0) - 1);
        root.counts = counts;
        if (counts[name] > 0 || !root.instances[name])
            return;
        const instances = Object.assign({}, root.instances);
        const instance = instances[name];
        delete instances[name];
        root.instances = instances;
        Qt.callLater(() => instance.destroy());
    }

    function get(name) {
        return root.instances[name] ?? null;
    }

    function held(name) {
        return (root.counts[name] ?? 0) > 0;
    }

    Connections {
        target: root.booted ? GlobalStates : null
        function onOverviewOpenChanged() {
            if (!GlobalStates.overviewOpen || root.held("overview"))
                return;
            GlobalStates.overviewOpen = false;
            RyokuHost.route([GlobalStates.searchOnlyMode ? "launcher" : "overview"]);
        }
        function onSessionOpenChanged() {
            if (!GlobalStates.sessionOpen || root.held("sessionScreen"))
                return;
            GlobalStates.sessionOpen = false;
            RyokuHost.route(["power"]);
        }
        function onCheatsheetOpenChanged() {
            if (!GlobalStates.cheatsheetOpen || root.held("cheatsheet"))
                return;
            GlobalStates.cheatsheetOpen = false;
            RyokuHost.route(["cheatsheet"]);
        }
        function onWallpaperSelectorOpenChanged() {
            if (!GlobalStates.wallpaperSelectorOpen || root.held("wallpaperSelector"))
                return;
            GlobalStates.wallpaperSelectorOpen = false;
            Quickshell.execDetached(["ryogami", "wallpaper", "ui"]);
        }
        // No part loads upstream's recording toolbar; Ryoku's capture card (Super+S)
        // is the recording launcher, and records through Ryoku's Recorder.
        function onRecordingToolbarOpenChanged() {
            if (!GlobalStates.recordingToolbarOpen || root.held("recordingToolbar"))
                return;
            GlobalStates.recordingToolbarOpen = false;
            GlobalStates.recordingToolbarOptionsOpen = false;
            RyokuHost.route(["screenshot"]);
        }
        function onRecordRegionRequested(sound) {
            Quickshell.execDetached([Directories.recordScriptPath, "--force-record", "--region"].concat(sound ? ["--sound"] : []));
        }
        function onSidebarRightOpenChanged() {
            // The control menu is Ryoku's route; it opens the selected sidebar, ii's or another.
            // While ii's own is the open one, its component answers a close itself.
            if (!GlobalStates.sidebarRightOpen || root.iiSidebarOpen)
                return;
            GlobalStates.sidebarRightOpen = false;
            RyokuHost.route(["quicksettings"]);
        }
    }

    // ii's recording surfaces (the bar's record indicator, the island's recording face and
    // the record buttons) read upstream's screenRecord state, which upstream's record.sh
    // wrote. Ryoku's Recorder owns recording, so its state is mirrored there; the item's
    // record.sh adapter turns the buttons into `ryoku-shell record` calls.
    function syncRecorder() {
        if (!root.booted)
            return;
        const rec = RyokuHost.recorder;
        const state = Persistent.states.screenRecord;
        const loading = rec.phase === "starting" || rec.phase === "stopping";
        if (state.active !== rec.active)
            state.active = rec.active;
        if (state.loading !== loading)
            state.loading = loading;
        if (state.paused !== rec.paused)
            state.paused = rec.paused;
        if (state.seconds !== rec.elapsedSec)
            state.seconds = rec.elapsedSec;
    }
    Connections {
        target: root.booted ? RyokuHost.recorder : null
        function onActiveChanged() { root.syncRecorder(); }
        function onPhaseChanged() { root.syncRecorder(); }
        function onPausedChanged() { root.syncRecorder(); }
        function onElapsedSecChanged() { root.syncRecorder(); }
    }
    // a states.json read back from disk carries the last session's values
    Connections {
        target: root.booted ? Persistent : null
        function onReadyChanged() { root.syncRecorder(); }
    }
}
