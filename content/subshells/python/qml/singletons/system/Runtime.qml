pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import "../.."
import "../../panels" as Panels
import "../../guide" as Settings
import shell.services as Ryoku
import "../../reusables/behavior" as Lazy

Item {
    id: runtime
    property int barUsers: 0
    property int dockUsers: 0
    property int launcherUsers: 0
    property int subshellUsers: 0
    // Parts selected on their own in Hub (qml/components/<kind>/python-*):
    // each counts here while Ryoku holds it, so the item stays in use.
    property int componentUsers: 0
    property int osdUsers: 0
    readonly property bool barActive: barUsers > 0
    readonly property bool subshellActive: subshellUsers > 0
    readonly property bool inUse: barUsers + dockUsers + launcherUsers + subshellUsers + componentUsers > 0

    function acquire(part) {
        componentUsers++;
        if (part === "osd") osdUsers++;
    }
    function release(part) {
        componentUsers = Math.max(0, componentUsers - 1);
        if (part === "osd") osdUsers = Math.max(0, osdUsers - 1);
    }
    readonly property var panels: panelLoader.item
    readonly property var dockMenu: dockMenuLoader.item
    readonly property var settingsHost: settings
    property bool panelRequested: false
    // Tab the settings window should show when it opens next ("" = keep).
    property string settingsTab: ""

    onBarActiveChanged: {
        if (!barActive) {
            panelRequested = false;
            OsdController.hide();
            TrayMenuController.hide();
            SideMusicController.hide();
        }
    }

    onInUseChanged: {
        if (!inUse) {
            panelRequested = false;
            settings.hide();
            DockAppMenuController.hide();
            DashboardController.hide();
        }
    }

    function openSettings(tab) {
        if (!runtime.inUse) return;
        runtime.settingsTab = tab ? String(tab) : "";
        settings.show();
    }
    function toggleSettings(tab) {
        if (!runtime.inUse) return;
        if (settings.open && !tab) {
            settings.hide();
            return;
        }
        runtime.openSettings(tab);
    }
    function closeSettings() { settings.hide(); }

    // Every command goes through ShellRouter once the panels host is up; the
    // host loads on demand when no bar keeps it alive.
    function command(action, target, argument) {
        if (!runtime.inUse) return;
        // A bare close shuts the settings window with every panel.
        if (action === "close" && !target) settings.hide();
        if (action !== "close" && !runtime.barActive) runtime.panelRequested = true;
        Qt.callLater(function() {
            ShellRouter.handleCommand(action || "", target || "", argument || "");
            // Hand-offs and settings leave nothing open in the host.
            runtime.releasePanelHost();
        });
    }

    function releasePanelHost() {
        Qt.callLater(function() {
            if (runtime.barActive) return;
            if (runtime.panels && runtime.panels.isVisible) return;
            runtime.panelRequested = false;
        });
    }

    Settings.SettingsWindow { id: settings }
    Loader {
        id: panelLoader
        active: runtime.inUse && (runtime.barActive || runtime.panelRequested)
        sourceComponent: Panels.Host {}
    }
    Connections {
        target: runtime.panels
        function onIsVisibleChanged() { runtime.releasePanelHost(); }
    }
    Loader {
        id: dockMenuLoader
        active: runtime.dockUsers > 0
        sourceComponent: DockAppMenu {}
    }
    // The OSD selected on its own: the bar's Popouts draws it while the bar is up.
    Loader {
        active: runtime.osdUsers > 0 && !runtime.barActive
        sourceComponent: Osd {}
    }
    // The calendar dashboard is a standalone surface (upstream Shell.qml):
    // built on first open, unloaded once it has stayed closed a while.
    Lazy.IdleLazyLoader {
        wanted: runtime.inUse && DashboardController.isVisible
        Dashboard {}
    }
    Connections {
        target: Ryoku.ShellState
        enabled: runtime.inUse
        function onSurfaceRequested(id, mon, context) {
            if (id === "python-settings") settings.toggle();
        }
    }
    IpcHandler {
        target: "python"
        function settings(): void { runtime.openSettings(); }
        function command(action: string, target: string, argument: string): void { runtime.command(action, target, argument); }
    }
}
