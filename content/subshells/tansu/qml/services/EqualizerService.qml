pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import shell.services as Ryoku

// Ryoku adapter: the 10-band equalizer is Ryoku's (Ryoku.Equalizer, which drives
// `ryoku-eq`). The card (EqualizerPopup.qml / PadScreen.qml) keeps upstream's members:
// the bands, the built-in presets and the preset in use come from Ryoku, and a band or a
// preset change goes straight to Ryoku, which applies and keeps it at once. So nothing
// is ever only previewed (`pending` stays false, save / revert / discard have nothing to
// do), and the parts of upstream's equalizer Ryoku does not have stay empty and inert:
// the preamp, your own saved curves, the EasyEffects chain picker and the Last.fm Auto
// mode (its genre lookups are not made).
Singleton {
    id: root

    // ===== the curve =====
    readonly property var bandLabels: Ryoku.Equalizer.bandLabels
    readonly property real bandRange: Ryoku.Equalizer.range
    readonly property real preampRange: 12

    readonly property var bands: Ryoku.Equalizer.gains
    readonly property real preamp: 0
    readonly property string presetName: Ryoku.Equalizer.preset
    readonly property bool pending: false
    readonly property bool needsManualSave: false

    readonly property var presetNames: Ryoku.Equalizer.presets

    readonly property var customPresets: ({})
    readonly property var customNames: []

    readonly property string activePreset: ""
    readonly property var availablePresets: []

    readonly property string lastfmKey: ""
    readonly property bool autoEnabled: false

    signal openRequested()

    function refresh() {
        Ryoku.Equalizer.refresh()
    }

    // ===== changing it =====
    function setBand(index, value) {
        const v = Math.max(-root.bandRange, Math.min(root.bandRange, Math.round(value)))
        if (root.bands[index] === v)
            return
        Ryoku.Equalizer.setBand(index, v)
    }

    function resetBand(index) {
        root.setBand(index, 0)
    }

    function setPreamp(value) {
    }

    function save() {
    }

    function revert() {
    }

    function discardIfPending() {
    }

    function applyPreset(name) {
        if (root.presetNames.indexOf(name) >= 0)
            Ryoku.Equalizer.applyPreset(name)
    }

    function applyAny(name) {
        root.applyPreset(name)
    }

    function saveCustom(name) {
    }

    function deleteCustom(name) {
    }

    function setActivePreset(name) {
    }

    function createActivePreset(name) {
    }

    function setLastfmKey(key) {
    }

    function toggleAuto() {
    }

    function setAuto(on) {
    }

    // ===== ipc =====
    IpcHandler {
        target: "tansu-eq"

        // Open (or put away) the equalizer card on the focused monitor.
        function open(): void {
            root.openRequested()
        }

        function preset(name: string): void {
            root.applyAny(name)
        }

        function get(): string {
            return JSON.stringify({
                bands: root.bands,
                preset: root.presetName,
                on: Ryoku.Equalizer.on
            })
        }
    }
}
