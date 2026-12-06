pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell

// Compositor config is Ryoku's (its own settings write it), so every writer
// here is a no-op and reloaded never fires. Paths are empty so nothing can be
// pointed at a config file.
Singleton {
    id: root
    signal reloaded()

    readonly property string configuratorScriptPath: ""

    readonly property string borderActiveKey: "general:col:active_border"
    readonly property string borderInactiveKey: "general:col:inactive_border"

    function setIdle(lock: int, screenOff: int, suspend: int) {
    }

    function set(key: string, value: var) {
    }

    function setMany(entries: var) {
    }

    function reset(key: string) {
    }

    function resetMany(keys: list<string>) {
    }

    // Pure colour formatting, kept for callers that build entries themselves.
    function toHyprColor(color, opacity) {
        const c = Qt.color(color)
        const hex = v => Math.round(Math.max(0, Math.min(1, v)) * 255).toString(16).padStart(2, "0")
        return `rgba(${hex(c.r)}${hex(c.g)}${hex(c.b)}${hex(opacity)})`
    }

    function borderColorEntries() {
        return ({})
    }

    function applyBorderColors() {
    }

    function resetBorderColors() {
    }

    function setAnimPreset(preset: string) {
    }
}
