pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell

// Compositor options belong to Ryoku. Nothing is read or written: get() hands
// back the caller's fallback so every control shows its default.
Singleton {
    id: root

    readonly property list<string> keys: []
    property var values: ({})

    function get(key, fallback) {
        const value = root.values[key]
        return value === undefined ? fallback : value
    }

    function apply(key, value) {
    }

    function refresh() {
    }
}
