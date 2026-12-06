pragma ComponentBehavior: Bound

import shell.barkit as Style
import QtQuick
import QtQuick.Layouts
import Quickshell
import Ryoku.Ui.Singletons
import Quickshell.Io
import shell.services
import shell.barkit as Pill

Item {
    id: root

    required property var colors

    readonly property var player: Media.player
    readonly property bool hasMedia: Media.present && player !== null
    readonly property color accent: hasMedia ? colors.accent(6) : colors.accent(4)

    readonly property var spectrumLevels: AudioBars.levels
    readonly property bool analyserWanted: root.hasMedia && Media.playing && !Perf.pillFrozen
    onAnalyserWantedChanged: AudioBars.setActive(root, root.analyserWanted)
    Component.onCompleted: AudioBars.setActive(root, root.analyserWanted)
    Component.onDestruction: AudioBars.setActive(root, false)

    readonly property string activeWindowTitle: {
        const title = Wm.focusedWindow ? String(Wm.focusedWindow.title || "") : ""
        return title.length > 0 ? title : "DESKTOP // IDLE"
    }

    readonly property string title: hasMedia
        ? String(player.trackTitle || player.identity || "UNTITLED SIGNAL")
        : activeWindowTitle

    readonly property string subtitle: {
        if (!hasMedia)
            return "ACTIVE WINDOW CHANNEL"
        const artist = Theme.joinArtists(player.trackArtists, player.trackArtist)
        return String(artist || player.trackAlbum || player.identity || "UNKNOWN ARTIST")
    }

    readonly property real progress: hasMedia && Number(player.length) > 0
        ? Math.max(0, Math.min(1, Number(player.position) / Number(player.length)))
        : 0

    Style.StyleRect {
        id: canvas
        anchors.fill: parent
        radius: Theme.radiusWidget
        color: hover.containsMouse ? root.colors.surface : root.colors.backgroundAlt
        border.width: 0
        clip: true

        Behavior on color {
            enabled: !Motion.reduce
            ColorAnimation { duration: Motion.fast; easing.type: Motion.easeStandard }
        }

        Rectangle {
            id: progressTrack
            visible: root.hasMedia
            anchors {
                left: parent.left
                right: parent.right
                bottom: parent.bottom
                leftMargin: Theme.paddingMd
                rightMargin: Theme.paddingMd
                bottomMargin: Theme.paddingSm
            }
            height: Theme.borderWidth
            radius: Theme.borderWidth / 2
            color: root.colors.surfaceHover

            Style.StyleRect {
                anchors {
                    left: parent.left
                    top: parent.top
                    bottom: parent.bottom
                }
                width: parent.width * root.progress
                radius: Theme.borderWidth / 2
                color: root.accent

                Behavior on width {
                    enabled: !Motion.reduce
                    NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic }
                }
            }
        }

        RowLayout {
            anchors {
                fill: parent
                leftMargin: Theme.paddingMd
                rightMargin: Theme.paddingMd
                bottomMargin: Theme.borderWidth
            }
            spacing: Theme.paddingMd

            Style.StyleRect {
                Layout.preferredWidth: Theme.iconLg
                Layout.preferredHeight: Theme.iconLg
                Layout.alignment: Qt.AlignVCenter
                radius: Theme.radiusWidget
                color: root.colors.surface
                border.width: 0
                clip: true

                Image {
                    id: album
                    anchors.fill: parent
                    source: root.hasMedia ? String(root.player.trackArtUrl || "") : ""
                    fillMode: Image.PreserveAspectCrop
                    asynchronous: true
                    cache: false
                    visible: root.hasMedia && status === Image.Ready
                }

                Pill.MaterialIcon {
                    anchors.centerIn: parent
                    visible: !album.visible
                    text: root.hasMedia ? "music_note" : "desktop_windows"
                    color: root.accent
                    font.pixelSize: Theme.iconMd
                    fill: 1
                }
            }

            ColumnLayout {
                Layout.fillWidth: true
                Layout.alignment: Qt.AlignVCenter
                spacing: 0

                Text {
                    Layout.fillWidth: true
                    text: root.title
                    color: root.colors.text
                    font.family: Theme.mono
                    font.pixelSize: Theme.fontSm
                    font.weight: Font.Black
                    elide: Text.ElideRight
                }

                Text {
                    Layout.fillWidth: true
                    text: root.subtitle.toUpperCase()
                    color: root.colors.muted
                    font.family: Theme.mono
                    font.pixelSize: Math.max(Theme.paddingMd, Theme.fontSm - Theme.paddingSm - Theme.borderWidth)
                    font.weight: Font.Bold
                    font.letterSpacing: 1.2
                    elide: Text.ElideRight
                }
            }

            Item {
                visible: root.hasMedia
                Layout.preferredWidth: visible ? Theme.iconLg * 2 : 0
                Layout.preferredHeight: Theme.iconMd
                Layout.alignment: Qt.AlignVCenter

                Row {
                    anchors {
                        right: parent.right
                        bottom: parent.bottom
                    }
                    spacing: Theme.borderWidth

                    Repeater {
                        model: 12

                        Item {
                            required property int index
                            width: 3
                            height: Theme.iconMd

                            Rectangle {
                                anchors {
                                    horizontalCenter: parent.horizontalCenter
                                    bottom: parent.bottom
                                }
                                width: 3
                                height: {
                                    const levels = root.spectrumLevels || []
                                    if (levels.length === 0)
                                        return Theme.borderWidth
                                    const sourceIndex = Math.min(
                                        levels.length - 1,
                                        Math.floor(index * levels.length / 12)
                                    )
                                    return Theme.borderWidth
                                        + Math.max(0, Math.min(1, Number(levels[sourceIndex]) || 0))
                                            * (Theme.iconMd - Theme.borderWidth)
                                }
                                radius: width / 2
                                color: root.colors.accent(index)

                                Behavior on height {
                                    enabled: !Motion.reduce
                                    NumberAnimation { duration: 70 }
                                }
                            }
                        }
                    }
                }
            }
        }

        MouseArea {
            id: hover
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: root.hasMedia ? Qt.PointingHandCursor : Qt.ArrowCursor
            onClicked: {
                if (root.hasMedia && root.player && root.player.canTogglePlaying)
                    Media.toggle()
            }
        }
    }
}
