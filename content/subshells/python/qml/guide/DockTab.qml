import QtQuick
import QtQuick.Layouts
import "../"
import "../reusables"
import Ryoku.Ui.Singletons as Ui
import shell.services as Ryoku

GuideTab {
    id: dockTabRoot

    function text(key, fallback) {
        const translated = I18n.t(key)
        return translated === key ? fallback : translated
    }

    anchors.fill: parent
    visible: rootObj.currentTab === tabIndex
    opacity: visible ? 1 : 0

    // Python's own dock options live in shell.json dock.python; the Stage Editor
    // only edits the design-independent dock keys.
    readonly property var behaviourToggles: [
        { key: "floating", id: "floating", fallback: false },
        { key: "onTop", id: "on_top", fallback: true },
        { key: "exclusive", id: "exclusive", fallback: false },
        { key: "smartAutohide", id: "smart_autohide", fallback: true },
        { key: "cascadeScale", id: "cascade_scale", fallback: false },
        { key: "iconsOnly", id: "icons_only", fallback: false },
        { key: "enableScrolling", id: "scrolling", fallback: false },
        { key: "overrideBoundsCorrection", id: "override_bounds", fallback: false }
    ]
    readonly property var behaviourSliders: [
        { key: "hoverScale", id: "hover_scale", fallback: 120, from: 100, to: 180, step: 5, unit: " %" },
        { key: "autohideTimeout", id: "timeout", fallback: 1000, from: 250, to: 5000, step: 250, unit: " ms" },
        { key: "visibleElements", id: "visible_elements", fallback: 7, from: 3, to: 15, step: 1, unit: "" }
    ]

    function dockValue(key, fallback) {
        return Ryoku.Dock.designCfg("python", key, fallback);
    }

    Flickable {
        anchors.fill: parent
        anchors.margins: rootObj.s(8)
        contentHeight: Math.max(height, dockColumn.implicitHeight + rootObj.s(48))
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        ColumnLayout {
            id: dockColumn
            x: (parent.width - width) / 2
            y: Math.max(rootObj.s(24), (parent.height - implicitHeight) / 2)
            width: Math.min(parent.width - rootObj.s(48), rootObj.s(620))
            spacing: rootObj.s(14)

            Text {
                Layout.fillWidth: true
                text: qsTr("Dock behaviour")
                color: ThemeBackend.text
                font.family: ThemeBackend.fontFamily
                font.pixelSize: rootObj.s(22)
                font.bold: true
                horizontalAlignment: Text.AlignHCenter
            }
            Text {
                Layout.fillWidth: true
                text: qsTr("The dock and launcher follow the desktop appearance chosen in Ryoku Settings.")
                color: ThemeBackend.subtext0
                font.family: ThemeBackend.fontFamily
                font.pixelSize: rootObj.s(12)
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.WordWrap
            }

            SettingsBlob {
                Repeater {
                    model: dockTabRoot.behaviourToggles
                    delegate: SettingsRow {
                        id: toggleRow
                        required property var modelData
                        rootObj: dockTabRoot.rootObj
                        title: dockTabRoot.text("guide.dock." + toggleRow.modelData.id + ".title", toggleRow.modelData.key)
                        description: dockTabRoot.text("guide.dock." + toggleRow.modelData.id + ".desc", "")

                        Toggle {
                            Layout.alignment: Qt.AlignRight | Qt.AlignVCenter
                            checked: Boolean(dockTabRoot.dockValue(toggleRow.modelData.key, toggleRow.modelData.fallback))
                            accentColor: ThemeBackend.mauve
                            baseColor: ThemeBackend.surface1
                            handleColor: ThemeBackend.crust
                            handleOffColor: ThemeBackend.text
                            onToggled: function(c) {
                                Ryoku.Dock.setDesignCfg("python", toggleRow.modelData.key, c);
                            }
                        }
                    }
                }

                Repeater {
                    model: dockTabRoot.behaviourSliders
                    delegate: SettingsRow {
                        id: sliderRow
                        required property var modelData
                        property real pending: Number(dockTabRoot.dockValue(sliderRow.modelData.key, sliderRow.modelData.fallback))
                        rootObj: dockTabRoot.rootObj
                        title: dockTabRoot.text("guide.dock." + sliderRow.modelData.id + ".title", sliderRow.modelData.key)
                        description: dockTabRoot.text("guide.dock." + sliderRow.modelData.id + ".desc", "")

                        Draggable {
                            Layout.alignment: Qt.AlignRight | Qt.AlignVCenter
                            Layout.rightMargin: rootObj.s(8)
                            implicitWidth: rootObj.s(200)
                            implicitHeight: rootObj.s(18)
                            from: sliderRow.modelData.from
                            to: sliderRow.modelData.to
                            stepSize: sliderRow.modelData.step
                            defaultValue: sliderRow.modelData.fallback
                            showValueBubble: true
                            valueFormatter: function(v) { return Math.round(v) + sliderRow.modelData.unit }
                            value: Number(dockTabRoot.dockValue(sliderRow.modelData.key, sliderRow.modelData.fallback))
                            backgroundColor: ThemeBackend.surface0
                            accentColor: ThemeBackend.mauve
                            handleColor: ThemeBackend.text
                            handleBorderColor: ThemeBackend.mantle
                            onMoved: function(val) { sliderRow.pending = Math.round(val); }
                            onDragFinished: Ryoku.Dock.setDesignCfg("python", sliderRow.modelData.key, sliderRow.pending)
                        }
                    }
                }
            }

            Text {
                Layout.fillWidth: true
                text: dockTabRoot.text("guide.dock.stage_desc", "Design, placement, size and pinned apps remain in Stage Editor.")
                color: ThemeBackend.subtext0
                font.family: ThemeBackend.fontFamily
                font.pixelSize: rootObj.s(11)
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.WordWrap
            }

            ClickButton {
                Layout.alignment: Qt.AlignHCenter
                implicitHeight: rootObj.s(40)
                horizontalPadding: rootObj.s(18)
                buttonText: dockTabRoot.text("guide.dock.open_stage", "Open Stage Editor")
                buttonIcon: "󰏘"
                accentColor: ThemeBackend.mauve
                textColor: ThemeBackend.crust
                cornerRadius: ThemeBackend.borderRadius
                onClicked: {
                    rootObj.closePopup()
                    Ui.Spawn.run(["qs", "-c", "shell", "ipc", "call", "desktop", "editSection", "dock", ""])
                }
            }
        }
    }
}
