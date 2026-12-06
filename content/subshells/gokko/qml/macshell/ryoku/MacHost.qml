pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Bluetooth
import shell.services as Ryoku

// The desktop-wide jobs MacShell used to do itself, handed to their Ryoku
// owners: session actions (no systemctl), the wallpaper (Ryogami), Night
// Shift, Keep Awake and Do Not Disturb (shared Ryoku state), forgetting a
// network (Ryoku's network service) or a device (BlueZ, as Ryoku's own
// Bluetooth menus do), updates (Hub) and screen recording (Ryoku's recorder,
// in place of MacBar's wf-recorder).
Singleton {
    // Gokko's themes: each MacShell accent is the store preset gokko-<accent>, with
    // -light for Light. Choosing Light or Dark (Dock Preferences, the Dark Mode menu
    // item, the Control Center tile) or an accent applies the matching one to the
    // whole desktop through Ryoku, which keeps "Restore my previous look"; Auto stays
    // MacShell's own. An accent that is none of the eight keeps blue's theme.
    readonly property var accentThemes: ({ "#0a84ff": "blue", "#bf5af2": "purple", "#ff375f": "pink", "#ff453a": "red",
        "#ff9f0a": "orange", "#ffd60a": "yellow", "#30d158": "green", "#8e8e93": "graphite" })

    // The accent of the Gokko theme Ryoku applied last (the shells index's
    // lookApplied), "" while another look or none is applied. Runtime holds the
    // Dock's and Menu Bar's accent to it, so the swatch picked shows once Ryoku
    // applied it and Light or Dark keeps it.
    readonly property string appliedAccent: {
        const applied = Ryoku.Shells.index ? Ryoku.Shells.index.lookApplied : null;
        const match = applied && applied.item === "gokko" ? /^gokko-([a-z]+)(-light)?$/.exec(String(applied.preset || "")) : null;
        return match ? Object.keys(accentThemes).find(hex => accentThemes[hex] === match[1]) || "" : "";
    }

    function applyTheme(accent, light) {
        const name = accentThemes[String(accent).toLowerCase()] || "blue";
        Quickshell.execDetached(["ryoku-shell", "shells", "apply", "gokko", "gokko-" + name + (light ? "-light" : "")]);
    }

    // win is the Dock or the Menu Bar; both keep accent, darkMode and setAppearance
    function chooseAppearance(win, mode) {
        win.setAppearance(mode);
        if (mode !== "auto")
            applyTheme(win.accent, mode === "light");
    }

    function chooseAccent(win, accent) {
        win.setLook("accent", accent);
        applyTheme(accent, !win.darkMode);
    }

    // Ryoku's recorder holds every capture, wherever it was started; the clock
    // leaves pauses out.
    readonly property bool recording: Ryoku.Recorder.active
    readonly property int recordingSecs: Ryoku.Recorder.elapsedSec

    // a monitor name records that monitor, an empty one the whole desktop
    function startRecording(monitor) {
        Ryoku.Recorder.start(monitor ? ["--monitor", String(monitor)] : ["--fullscreen"]);
    }

    function stopRecording() {
        Ryoku.Recorder.stop();
    }

    // lock | suspend | logout | reboot | shutdown
    function session(action) {
        Ryoku.SessionActions.run(String(action));
    }

    function setWallpaper(path) {
        if (path)
            Quickshell.execDetached(["ryogami", "wallpaper", "set", String(path)]);
    }

    function nightLight(on, kelvin) {
        if (Ryoku.Nightlight.on !== (on === true))
            Ryoku.Nightlight.setEnabled(on === true, Number(kelvin) || Ryoku.Nightlight.temperature);
    }

    function keepAwake(on) {
        if (Ryoku.Flags.keepAwake !== (on === true))
            Ryoku.Flags.keepAwake = on === true;
    }

    function setDnd(on) {
        if (Ryoku.Flags.dnd !== (on === true))
            Ryoku.Flags.dnd = on === true;
    }

    function forgetWifi(ssid) {
        if (ssid)
            Ryoku.Network.forgetWifi(String(ssid));
    }

    function forgetDevice(address) {
        const wanted = String(address || "").toUpperCase();
        const devices = Bluetooth.devices.values;
        for (let i = 0; i < devices.length; i++) {
            if (String(devices[i].address).toUpperCase() === wanted) {
                devices[i].forget();
                return;
            }
        }
    }

    function openUpdates() {
        Quickshell.execDetached(["ryoku-shell", "hub", "open", "updates"]);
    }
}
