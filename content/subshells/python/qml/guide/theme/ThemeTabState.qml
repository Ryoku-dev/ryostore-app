import QtQuick
import Quickshell
import "../"
import "../../"
import "../../reusables"
import "../../bar"
import "ThemeCatalog.js" as Catalog

// Ryoku: upstream's ThemeTabState also holds the wallpaper folder, font, radius,
// opacity, blur, Matugen and custom-theme state. Ryoku owns wallpaper, fonts and
// colours (the tab's "Desktop appearance" row opens them), so what remains is the
// theme list: Serpantinum's themes from ThemeCatalog.js, filtered and revealed as
// upstream does, each applied as its store preset through Ryoku, plus upstream's
// opt-in christmas decorations switch (theme.christmasDecorations).
GuideTab {
    id: themeTabRoot

    ConfigSection {
        id: themeCfg
        section: "theme"
        defaults: ({ "christmasDecorations": false })
    }

    ConfigSection {
        id: barCfg
        section: "bar"
    }

    property var christmasBarRestore: ({})

    JsonStateFile {
        id: christmasBarState
        path: Caching.stateDir + "/christmas_bar_restore.json"
        onLoaded: (json) => themeTabRoot.christmasBarRestore = JSON.parse(json) || {}
    }

    readonly property bool currentChristmasDecorations: themeCfg.values.christmasDecorations === true

    // Ryoku owns the wallpaper; the tiles' wallpaper-backed (Matugen) preview stays off.
    readonly property string currentWallpaperPath: ""
    readonly property bool isWallpaperVideo: false
    readonly property int wallpaperRevision: 0

    property var systemPresets: Catalog.themes
    property var userPresets: []
    property string themeSearchText: ""

    // The active theme is the one Ryoku applied last (ThemeBackend.appliedPreset).
    readonly property string currentPreset: {
        for (let i = 0; i < systemPresets.length; i++) {
            let p = systemPresets[i];
            if (!p.isDivider && p.preset === ThemeBackend.appliedPreset) return p.name;
        }
        return "";
    }

    property var filteredUserPresets: []

    property var filteredSystemPresets: {
        let txt = themeSearchText.trim().toLowerCase();
        let result = [];
        let pendingDivider = false;
        for (let i = 0; i < themeTabRoot.systemPresets.length; i++) {
            let p = themeTabRoot.systemPresets[i];
            if (p.isDivider) {
                pendingDivider = true;
            } else {
                if (txt === "" || (p.name && p.name.toLowerCase().indexOf(txt) !== -1)) {
                    if (pendingDivider) {
                        result.push({ isDivider: true });
                        pendingDivider = false;
                    }
                    result.push(p);
                }
            }
        }
        return result;
    }

    readonly property int presetTotal: Math.max(filteredUserPresets.length, filteredSystemPresets.length)
    property int revealedCount: 0

    function restartReveal() {
        themeTabRoot.revealedCount = Math.min(themeTabRoot.presetTotal, 12);
        if (themeTabRoot.revealedCount < themeTabRoot.presetTotal) revealTimer.restart();
        else revealTimer.stop();
    }

    onFilteredSystemPresetsChanged: restartReveal()
    Component.onCompleted: restartReveal()

    FrameAnimation {
        id: revealTimer
        onTriggered: {
            themeTabRoot.revealedCount = Math.min(themeTabRoot.presetTotal, themeTabRoot.revealedCount + 8);
            if (themeTabRoot.revealedCount >= themeTabRoot.presetTotal) revealTimer.stop();
        }
    }

    function getCardBase(m) { return m.colors && m.colors.base ? m.colors.base : ThemeBackend.base; }
    function getCardText(m) { return m.colors && m.colors.text ? m.colors.text : ThemeBackend.text; }
    function getCardSurface(m) { return m.colors && m.colors.surface0 ? m.colors.surface0 : ThemeBackend.surface0; }
    function getCardColor(m, key) { return (m.colors && m.colors[key]) ? m.colors[key] : ThemeBackend[key]; }
    function getCardDots(m) {
        if (m.colors) return [m.colors.text || ThemeBackend.text, m.colors.blue || ThemeBackend.blue, m.colors.mauve || ThemeBackend.mauve, m.colors.peach || ThemeBackend.peach, m.colors.green || ThemeBackend.green, m.colors.red || ThemeBackend.red];
        return [];
    }

    // Ryoku applies the theme's preset (python-<theme>) to the whole desktop and keeps
    // "Restore my previous look" in Hub.
    function applyPreset(modelData) {
        if (!modelData || !modelData.preset) return;
        Quickshell.execDetached(["ryoku-shell", "shells", "apply", "python", modelData.preset]);
    }

    function updateChristmasDecorationsSetting(val) {
        themeCfg.set("christmasDecorations", val);
        if (val) applyChristmasBarFaces();
        else restoreChristmasBarFaces();
    }

    function applyChristmasBarFaces() {
        let restore = {};
        let patch = {};
        let ids = BarModuleRegistry.moduleIds();
        for (let i = 0; i < ids.length; i++) {
            let t = BarModuleRegistry.types[ids[i]];
            let target = ids[i] === "workspaces" ? "christmas-2" : "christmas";
            if (!t.styleKey || !t.variants || !t.variants[target]) continue;
            let current = BarModuleRegistry.getModuleVariant(ids[i]);
            if (String(current).indexOf("christmas") === 0) continue;
            restore[t.styleKey] = { before: current, applied: target };
            patch[t.styleKey] = target;
        }
        themeTabRoot.christmasBarRestore = restore;
        christmasBarState.save(restore);
        barCfg.setMany(patch);
    }

    function restoreChristmasBarFaces() {
        let restore = themeTabRoot.christmasBarRestore || {};
        let bar = (Config.rawSettings && Config.rawSettings.bar) || {};
        let patch = {};
        let keys = Object.keys(restore);
        for (let i = 0; i < keys.length; i++) {
            let entry = restore[keys[i]];
            if (entry && bar[keys[i]] === entry.applied) patch[keys[i]] = entry.before;
        }
        themeTabRoot.christmasBarRestore = {};
        christmasBarState.save({});
        barCfg.setMany(patch);
    }
}
