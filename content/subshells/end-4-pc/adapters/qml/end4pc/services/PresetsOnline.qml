pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import "../modules/common"

// The online gallery downloads presets that rewrite the config, wallpaper and
// colours, none of which the item may set under Ryoku. Nothing is fetched: the
// gallery stays empty and quiet, with no error to show.
Singleton {
    id: root

    readonly property string thumbsDir: `${Directories.cache}/presets_online_thumbs`
    readonly property string indexPath: `${Directories.cache}/presets_online_index.json`
    readonly property real staleAfterMs: 6 * 60 * 60 * 1000

    property var entries: []
    property real lastFetched: 0
    readonly property bool stale: false
    property string error: ""
    property bool loading: false
    property string downloadingName: ""
    property int previewLimit: 3
    property var activeEntry: null

    readonly property var sources: [
        { repo: "pctrade/end4-pCpresets", branch: "main", prefix: "pctrade--", sanitize: true, rootWallpapers: false, authorsBranch: "gallery-data" },
        { repo: "Blapples/wallpapers", branch: "main", prefix: "", sanitize: false, rootWallpapers: true }
    ]

    readonly property var pending: root.entries

    function thumbFor(entry) {
        return ""
    }

    function generateThumbs() {
    }

    function ensureFresh() {
    }

    function refresh() {
    }

    function download(entry) {
    }

    function originOf(name) {
        for (const src of root.sources)
            if (src.prefix !== "" && name.startsWith(src.prefix)) return src.repo
        const plain = root.sources.find(src => src.prefix === "")
        return plain ? plain.repo : "gallery"
    }

    function displayName(name) {
        for (const src of root.sources)
            if (src.prefix !== "" && name.startsWith(src.prefix)) return name.slice(src.prefix.length)
        return name
    }

    function rawUrl(path, base) {
        return `${base}${path.split("/").map(encodeURIComponent).join("/")}`
    }

    function cacheDir() {
        return `${Directories.cache}/presets`
    }

    function assetDir(name) {
        return `${root.cacheDir()}/assets/${name}`
    }

    function shQuote(str) {
        return "'" + String(str).replace(/'/g, "'\"'\"'") + "'"
    }
}
