pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Wayland
import shell.services
import "ThemeCatalog.js" as Catalog

// CHROMA's theme browser (ThemePanel.qml at aethctl/chroma-shell ac23177b) on
// Ryoku: the same 5-column grid of its 25 themes under the bar. Upstream
// recoloured only the bar; here a card applies that theme's preset through
// Ryoku (`ryoku-shell shells apply chroma <preset>`), which recolours the whole
// desktop and keeps "Restore my previous look" in Hub. The bar loads this
// window only while it is open.
PanelWindow {
    id: panelWindow

    required property var colors
    required property int barHeight

    signal closeRequested()

    readonly property var themes: Catalog.themes

    // The active theme is the one Ryoku applied last.
    readonly property int activeIndex: Catalog.activeIndex(Shells.index ? Shells.index.lookApplied : null)

    function apply(index) {
        Quickshell.execDetached(["ryoku-shell", "shells", "apply", "chroma", themes[index].preset])
    }

    anchors {
        left: true
        right: true
        top: true
        bottom: true
    }
    exclusionMode: ExclusionMode.Ignore
    color: "transparent"

    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    WlrLayershell.namespace: "ryoku-chroma-themes"

    Rectangle {
        anchors.fill: parent
        color: "#26000000"

        MouseArea {
            anchors.fill: parent
            onClicked: panelWindow.closeRequested()
        }
    }

    Rectangle {
        id: panel

        width: Math.min(1080, panelWindow.width - 64)
        height: Math.min(610, panelWindow.height - panelWindow.barHeight - 54)
        anchors {
            horizontalCenter: parent.horizontalCenter
            top: parent.top
            topMargin: panelWindow.barHeight + 22
        }

        color: panelWindow.colors.background
        radius: Theme.radiusWindow
        border.width: Theme.borderWidth
        border.color: panelWindow.colors.border
        clip: true

        MouseArea { anchors.fill: parent }

        Row {
            anchors {
                left: parent.left
                right: parent.right
                top: parent.top
            }
            height: 5

            Repeater {
                model: 7

                Rectangle {
                    required property int index
                    width: panel.width / 7
                    height: 5
                    color: panelWindow.colors.accent(index)
                }
            }
        }

        ColumnLayout {
            anchors {
                fill: parent
                topMargin: 20
                bottomMargin: 16
                leftMargin: 18
                rightMargin: 18
            }
            spacing: 12

            RowLayout {
                Layout.fillWidth: true
                Layout.preferredHeight: 42

                Text {
                    Layout.fillWidth: true
                    text: "CHROMA // THEMES"
                    color: panelWindow.colors.textStrong
                    font.family: Theme.mono
                    font.pixelSize: Theme.fontLg
                    font.weight: Font.Black
                    font.letterSpacing: 0.7
                }

                Text {
                    text: panelWindow.activeIndex >= 0 ? panelWindow.themes[panelWindow.activeIndex].name : ""
                    color: panelWindow.colors.accent(0)
                    font.family: Theme.mono
                    font.pixelSize: Theme.fontSm
                    font.weight: Font.Black
                }

                Rectangle {
                    width: 40
                    height: 40
                    radius: Theme.radiusWidget
                    color: closeMouse.containsMouse ? panelWindow.colors.accent(0) : panelWindow.colors.surface
                    border.width: closeMouse.containsMouse ? 0 : Theme.borderWidth
                    border.color: panelWindow.colors.border

                    Text {
                        anchors.centerIn: parent
                        text: "×"
                        color: closeMouse.containsMouse ? panelWindow.colors.inkOn(parent.color) : panelWindow.colors.text
                        font.pixelSize: 21
                        font.weight: Font.Black
                    }

                    MouseArea {
                        id: closeMouse
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: panelWindow.closeRequested()
                    }
                }
            }

            GridLayout {
                Layout.fillWidth: true
                Layout.fillHeight: true
                columns: 5
                rowSpacing: 8
                columnSpacing: 8

                Repeater {
                    model: panelWindow.themes.length

                    Rectangle {
                        id: themeCard

                        required property int index
                        readonly property var theme: panelWindow.themes[index]
                        readonly property bool selected: panelWindow.activeIndex === index

                        Layout.fillWidth: true
                        Layout.fillHeight: true
                        Layout.minimumHeight: 74

                        color: selected
                            ? theme.colours[0]
                            : themeMouse.containsMouse
                                ? theme.surfaceHover
                                : theme.surface
                        radius: Theme.radiusWidget
                        border.width: selected ? 0 : Theme.borderWidth
                        border.color: theme.border

                        Behavior on color {
                            enabled: !Motion.reduce
                            ColorAnimation { duration: 130 }
                        }

                        ColumnLayout {
                            anchors {
                                fill: parent
                                margins: 10
                            }
                            spacing: 6

                            Text {
                                Layout.fillWidth: true
                                text: themeCard.theme.name
                                color: themeCard.selected ? themeCard.theme.ink : themeCard.theme.text
                                font.family: Theme.mono
                                font.pixelSize: Theme.fontSm
                                font.weight: Font.Black
                                elide: Text.ElideRight
                            }

                            Item { Layout.fillHeight: true }

                            Row {
                                spacing: 4

                                Repeater {
                                    model: 5

                                    Rectangle {
                                        required property int index
                                        width: 18
                                        height: 7
                                        radius: 3
                                        color: themeCard.theme.colours[index]
                                    }
                                }
                            }
                        }

                        MouseArea {
                            id: themeMouse
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: panelWindow.apply(themeCard.index)
                        }
                    }
                }
            }
        }
    }
}
