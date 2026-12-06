pragma Singleton

import Quickshell

// Ryoku runs its own welcome and owns the wallpaper, so the item never greets,
// sets a default wallpaper or opens a welcome window.
Singleton {
    id: root
    property string firstRunFilePath: ""
    property string firstRunFileContent: ""
    property string firstRunNotifSummary: ""
    property string firstRunNotifBody: ""
    property string defaultWallpaperPath: ""
    property string welcomeQmlPath: ""

    function load() {
    }

    function enableNextTime() {
    }

    function disableNextTime() {
    }

    function handleFirstRun() {
    }
}
