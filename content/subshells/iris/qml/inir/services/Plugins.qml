pragma Singleton

import QtQuick
import Quickshell

// Ryoku seam for iNiR's plugin host. Ryoku installs Shima as a store subshell, not as an iNiR family plugin, so there
// are no plugin manifests: no family hands a part over, and shared surfaces (FamilyStyle, FamilyPart) wear their own
// Appearance defaults, as they did before iNiR 3.0 split the families out.
Singleton {
    id: root

    readonly property bool ready: true
    readonly property var families: []
    readonly property string active: "iris"

    function part(id: string, name: string): string { return "" }
    function flag(id: string, name: string): bool { return false }
}
