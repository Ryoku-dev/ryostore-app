pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import QtQml
import Quickshell
import Quickshell.Io
import shell.services as Ryoku

// Ryoku adapter for Ambxst's PresetsService, the model behind the bar's magic
// wand (PresetsTab). Upstream scanned assets/presets and ~/.config/ambxst/presets
// and loaded one by copying its JSON files over the config. Here the presets are
// the item's own ported ones, as Ryoku's shells index lists them (derived from
// upstream's assets/presets), each with its author from that upstream folder's
// info.json. Loading one runs `ryoku-shell shells apply oxta <id>`, the same
// apply as Hub's: the parts and settings, then windows, fonts and light or dark,
// keeping the user's own look for "Restore my previous look". The preset in use
// is the one Ryoku recorded last (the index's lookApplied).
// User presets (save, update, rename, delete) are left out: Ryoku applies only
// an item's catalogue presets, so a saved copy of the settings would have no
// apply path. savesUserPresets keeps PresetsTab's create and update rows away.
Singleton {
    id: root

    readonly property string itemId: "oxta"
    readonly property bool savesUserPresets: false

    // upstream's preset folders; they keep the Ambxst name the port shows as 0xta
    readonly property string presetsDir: decodeURIComponent(Qt.resolvedUrl("../../../data/source/presets").toString().replace("file://", ""))

    // the item's presets in Ryoku's shells index: { id, name, data, ... }
    readonly property var rows: {
        const record = Ryoku.Shells.item(root.itemId);
        const provided = record && record.provides && Array.isArray(record.provides.preset) ? record.provides.preset : [];
        return provided.filter(row => row && typeof row.id === "string" && row.id !== "" && typeof row.name === "string" && row.name !== "");
    }

    // author and authorUrl of each preset (info.json), by preset name
    property var infos: ({})

    // Available presets, in upstream's shape
    readonly property var presets: {
        const list = root.rows.map(row => {
            const info = root.infos[row.name] || {};
            return {
                id: row.id,
                name: row.name,
                path: root.sourceDir(row.name),
                isOfficial: true,
                configFiles: [],
                author: typeof info.author === "string" && info.author !== "" ? info.author : "Unknown",
                authorUrl: typeof info.authorUrl === "string" ? info.authorUrl : ""
            };
        });
        // Sort: Official first (alphabetical), then Custom (alphabetical)
        list.sort((a, b) => {
            if (a.isOfficial && !b.isOfficial) return -1;
            if (!a.isOfficial && b.isOfficial) return 1;
            return a.name.localeCompare(b.name);
        });
        return list;
    }
    onPresetsChanged: root.presetsUpdated()

    // The preset Ryoku applied last, while it keeps the user's own look.
    readonly property string activePreset: {
        const applied = Ryoku.Shells.index ? Ryoku.Shells.index.lookApplied : null;
        if (!applied || applied.item !== root.itemId)
            return "";
        const preset = root.presets.find(p => p.id === applied.preset);
        return preset ? preset.name : "";
    }

    // Current preset being applied
    property string currentPreset: ""

    // Signal when presets change
    signal presetsUpdated()

    // "0xta Default" is upstream's "Ambxst Default"
    function sourceDir(name) {
        return root.presetsDir + "/" + name.replace(/^0xta /, "Ambxst ");
    }

    // Load a preset by name
    function loadPreset(presetName: string) {
        if (presetName === "") {
            console.warn("Cannot load empty preset name")
            return
        }
        if (applyProcess.running) {
            console.warn("A preset is still being applied:", root.currentPreset)
            return
        }

        const preset = presets.find(p => p.name === presetName)
        if (!preset) {
            console.warn("Preset not found in list:", presetName)
            return
        }

        console.log("Loading preset:", presetName)
        currentPreset = presetName
        applyProcess.command = ["ryoku-shell", "shells", "apply", root.itemId, preset.id]
        applyProcess.running = true
    }

    // Load process
    Process {
        id: applyProcess
        running: false

        stderr: StdioCollector {
            id: applyErrors
        }

        onExited: function(exitCode) {
            if (exitCode === 0) {
                console.log("Preset loaded successfully:", root.currentPreset)
                Notifications.notifyInternal({summary: "Preset Loaded", body: `Preset "${root.currentPreset}" loaded successfully.`, appName: "Presets"})
            } else {
                const reason = applyErrors.text.trim()
                console.warn("Failed to load preset:", root.currentPreset, reason)
                Notifications.notifyInternal({summary: "Error", body: `Failed to load preset "${root.currentPreset}".` + (reason !== "" ? "\n" + reason : ""), appName: "Presets", urgency: "critical"})
            }
            root.currentPreset = ""
        }
    }

    // Preset metadata (upstream read every info.json with grep)
    Instantiator {
        model: root.rows.map(row => row.name)
        delegate: FileView {
            required property string modelData
            path: root.sourceDir(modelData) + "/info.json"
            printErrors: false
            onLoaded: {
                try {
                    const next = Object.assign({}, root.infos);
                    next[modelData] = JSON.parse(text());
                    root.infos = next;
                } catch (e) {
                    console.warn("Failed to parse metadata for preset:", modelData, e);
                }
            }
        }
    }

    // PresetsTab calls this when it opens; the index is read by Ryoku.Shells.
    function initialize() {
    }
}
