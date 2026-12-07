pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import shell.services as Ryoku
import inir.modules.common
import inir.modules.common.functions
import inir.modules.common.widgets
import inir.services

Singleton {
    id: root

    readonly property bool enabled: Config.options?.appearance?.wallpaperTheming?.enableCava ?? true
    readonly property string colorSource: Config.options?.appearance?.cava?.colorSource ?? "theme"
    readonly property bool useCoverSource: root.colorSource === "cover"
    readonly property int gradientCount: Math.max(1,
        Math.min(8, Config.options?.appearance?.cava?.gradientCount ?? 8))

    function _clamp01(value): real {
        return Math.max(0, Math.min(1, value))
    }

    function _visualColor(value, fallback, saturationFloor, saturationBoost, hueShift): color {
        let source = Qt.color(value)
        const fallbackColor = Qt.color(fallback)
        if (!source.valid)
            source = fallbackColor

        let hue = source.hslHue
        if (!(hue >= 0))
            hue = fallbackColor.hslHue >= 0 ? fallbackColor.hslHue : 0
        hue = (hue + hueShift / 360 + 1) % 1

        const saturation = root._clamp01(Math.max(saturationFloor,
            source.hslSaturation * saturationBoost))
        const minimumLightness = Appearance.m3colors.darkmode ? 0.46 : 0.28
        const maximumLightness = Appearance.m3colors.darkmode ? 0.72 : 0.58
        const lightness = Math.max(minimumLightness,
            Math.min(maximumLightness, source.hslLightness))
        return Qt.hsla(hue, saturation, lightness, 1)
    }

    function _mixColor(first, second, amount): color {
        const a = Qt.color(first)
        const b = Qt.color(second)
        const t = root._clamp01(amount)
        return Qt.rgba(
            a.r + (b.r - a.r) * t,
            a.g + (b.g - a.g) * t,
            a.b + (b.b - a.b) * t,
            1)
    }

    function _resamplePalette(source, count): var {
        const palette = []
        for (let i = 0; i < source.length; ++i) {
            const color = Qt.color(source[i])
            if (color.valid)
                palette.push(color)
        }
        if (palette.length === 0)
            palette.push(Qt.color(Appearance.colors.colPrimary))

        const output = []
        const targetCount = Math.max(1, Math.min(8, count))
        if (targetCount === 1)
            return [palette[Math.floor(palette.length / 2)]]
        for (let i = 0; i < targetCount; ++i) {
            const position = i * (palette.length - 1) / Math.max(1, targetCount - 1)
            const lower = Math.floor(position)
            const upper = Math.min(palette.length - 1, lower + 1)
            output.push(root._mixColor(palette[lower], palette[upper], position - lower))
        }
        return output
    }

    readonly property var themeColors: [Ryoku.Theme.primary, Ryoku.Theme.secondary, Ryoku.Theme.tertiary]
    property var configuredCavaColors: []
    readonly property var cavaColors: root.configuredCavaColors.length ? root.configuredCavaColors : root.themeColors

    function readCavaPalette(): void {
        let section = ""
        let gradient = false
        let foreground = ""
        const stops = []
        for (const line of String(cavaFile.text() ?? "").split(/\r?\n/)) {
            const text = line.trim()
            if (!text || text.startsWith(";") || text.startsWith("#")) continue
            const header = text.match(/^\[([^\]]+)\]$/)
            if (header) { section = header[1].toLowerCase(); continue }
            if (section !== "color") continue
            const flag = text.match(/^gradient\s*=\s*([01])\s*$/)
            if (flag) gradient = flag[1] === "1"
            const colour = text.match(/^([a-z0-9_]+)\s*=\s*['"]?(#[0-9a-f]{6})['"]?/i)
            if (!colour) continue
            if (colour[1] === "foreground") foreground = colour[2]
            const stop = colour[1].match(/^gradient_color_(\d+)$/)
            if (stop) stops.push([Number(stop[1]), colour[2]])
        }
        stops.sort((a, b) => a[0] - b[0])
        const colors = gradient ? stops.map(stop => stop[1]) : []
        if (!colors.length && foreground) colors.push(foreground)
        root.configuredCavaColors = colors.map(color => Qt.color(color))
    }

    FileView {
        id: cavaFile
        path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/cava/config"
        watchChanges: true
        printErrors: false
        onLoaded: root.readCavaPalette()
        onFileChanged: reload()
        onLoadFailed: root.configuredCavaColors = []
    }

    // Vibrant is not merely a brighter primary. It deliberately widens hue
    // separation so the selected source is obvious even on a small bar.
    readonly property var vibrantColors: [
        root._visualColor(Appearance.colors.colSecondary,
            Appearance.colors.colPrimary, 0.82, 1.9, -18),
        root._visualColor(Appearance.colors.colPrimary,
            Appearance.colors.colPrimary, 0.88, 2.0, 0),
        root._visualColor(Appearance.colors.colTertiary,
            Appearance.colors.colPrimary, 0.82, 1.9, 22),
        root._visualColor(Appearance.colors.colPrimary,
            Appearance.colors.colPrimary, 0.84, 2.0, 48),
    ]

    readonly property string coverSourceUrl: {
        if (MprisController.isYtMusicActive && YtMusic.currentVideoId)
            return YtMusic.currentThumbnail ?? ""
        return MprisController.artUrlOf(MprisController.activePlayer) ?? ""
    }

    readonly property string coverTitle: MprisController.isYtMusicActive && YtMusic.currentVideoId
        ? YtMusic.currentTitle
        : (MprisController.titleOf(MprisController.activePlayer) ?? "")

    readonly property string coverArtist: MprisController.isYtMusicActive && YtMusic.currentVideoId
        ? YtMusic.currentArtist
        : (MprisController.artistOf(MprisController.activePlayer) ?? "")

    readonly property string coverAlbum: MprisController.isYtMusicActive && YtMusic.currentVideoId
        ? ""
        : (MprisController.activePlayer?.trackAlbum ?? "")

    MediaArtworkResolver {
        id: coverArt
        sourceUrl: root.coverSourceUrl
        title: root.coverTitle
        artist: root.coverArtist
        album: root.coverAlbum
        cacheDirectory: Directories.coverArt

    }

    ColorQuantizer {
        id: coverQuantizer
        source: root.useCoverSource && coverArt.ready ? coverArt.displaySource : ""
        depth: 2
        rescaleSize: 64
    }

    readonly property bool coverPaletteAvailable: root.useCoverSource
        && coverArt.ready
        && (coverQuantizer?.colors?.length ?? 0) > 0

    readonly property var coverColors: {
        const raw = coverQuantizer?.colors ?? []
        if (!root.coverPaletteAvailable)
            return root.themeColors

        const palette = []
        const maximum = Math.min(4, raw.length)
        for (let i = 0; i < maximum; ++i) {
            palette.push(root._visualColor(raw[i],
                root.themeColors[i % root.themeColors.length], 0.46, 1.35, 0))
        }
        while (palette.length < 3)
            palette.push(root.themeColors[palette.length % root.themeColors.length])
        return palette
    }

    readonly property var sourceColors: root.colorSource === "vibrant"
        ? root.vibrantColors
        : root.colorSource === "cover"
            ? root.coverColors
            : root.cavaColors
    readonly property var visualizerColors: root._resamplePalette(
        root.sourceColors, root.gradientCount)
    readonly property color primaryColor: root.visualizerColors.length > 0
        ? root.visualizerColors[Math.floor(root.visualizerColors.length / 2)]
        : Appearance.colors.colPrimary
}
