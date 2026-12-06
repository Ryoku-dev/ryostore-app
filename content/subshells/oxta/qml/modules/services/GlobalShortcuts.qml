pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import "../globals"
import "../widgets/config"

// Ryoku adapter for Ambxst's GlobalShortcuts. Upstream's mkfifo listener and
// `ambxst run` subscriber are Ryoku's routes now: keybinds reach 0xta's parts
// through Ryoku's launcher, clipboard, overview, power and wallpaper routes,
// and Super+. through `[shell] settingsWindow`. What stays is upstream's
// toggleSettings, which the dashboard's gear calls, and the settings window
// it shows, which upstream's shell.qml loaded while it was visible.
Singleton {
    id: root

    function toggleSettings(screenName) {
        const willOpen = !GlobalStates.settingsWindowVisible;
        if (willOpen) {
            // Ryoku's Wm cannot focus an output: the window opens where focus
            // is, and a named screen only picks the workspace it moves to.
            const targetMonitor = screenName ? AxctlService.monitorFor(screenName) : AxctlService.focusedMonitor;
            GlobalStates.settingsTargetWorkspaceId = targetMonitor?.activeWorkspace?.id || AxctlService.focusedMonitor?.activeWorkspace?.id || AxctlService.focusedWorkspace?.id || 0;
            GlobalStates.settingsTargetScreenName = targetMonitor?.name || AxctlService.focusedMonitor?.name || "";
            Qt.callLater(() => Visibilities.setActiveModule(""));
        }
        GlobalStates.settingsWindowVisible = willOpen;
    }

    // Zero cost until opened; the window goes away again when it closes.
    LazyLoader {
        active: SuspendManager.wakeReady && GlobalStates.settingsWindowVisible

        SettingsWindow {}
    }
}
