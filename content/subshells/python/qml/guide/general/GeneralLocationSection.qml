import QtQuick
import QtQuick.Layouts
import shell.services as Host
import "../../"
import "../../reusables"
import "../../reusables/guide"

SettingsBlob {
    id: section
    required property var tab
    readonly property var rootObj: tab.rootObj
    property alias placeInput: placeInput
    property alias weatherUnitDropdown: weatherUnitDropdown
    // Ryoku's weather unit setting; "auto" follows the locale.
    readonly property var weatherUnitCodes: ["auto", "celsius", "fahrenheit"]

    SettingsRow {
        rootObj: section.tab.rootObj
        settingId: "general_location"
        icon: "󰍎"
        title: I18n.t("guide.general.location.title")
        description: I18n.t("guide.general.location.desc")
        searchKeywords: "location city place weather sunset"
        showDivider: section.tab.isLocEditOpen
        dividerColor: Qt.alpha(ThemeBackend.surface1, 0.2)
        innerSpacing: section.tab.isLocEditOpen ? rootObj.s(12) : 0
        Behavior on innerSpacing { NumberAnimation { duration: 250; easing.type: Easing.OutCubic } }

        LoaderIcon {
            id: detectLoader
            Layout.preferredWidth: rootObj.s(32)
            Layout.preferredHeight: rootObj.s(32)
            Layout.alignment: Qt.AlignVCenter
            running: Location.isDetecting
            visible: Location.isDetecting
            accentColor: ThemeBackend.mauve
        }

        ClickButton {
            implicitHeight: rootObj.s(32)
            buttonText: I18n.t("guide.general.location.autodetect")
            buttonIcon: "󰢹"
            accentColor: ThemeBackend.surface0
            textColor: ThemeBackend.text
            cornerRadius: ThemeBackend.borderRadius
            horizontalPadding: rootObj.s(12)
            iconFontSize: rootObj.s(15)
            textFontSize: rootObj.s(12)
            onTriggered: {
                section.tab.isLocEditOpen = false;
                Location.detectAuto();
            }
        }

        IconButton {
            Layout.preferredWidth: rootObj.s(32)
            Layout.preferredHeight: rootObj.s(32)
            cornerRadius: ThemeBackend.borderRadius
            buttonIcon: "󰏫"
            iconFontSize: rootObj.s(16)
            accentColor: section.tab.isLocEditOpen ? ThemeBackend.surface1 : ThemeBackend.surface0
            textColor: section.tab.isLocEditOpen ? ThemeBackend.mauve : ThemeBackend.text
            onClicked: section.tab.isLocEditOpen = !section.tab.isLocEditOpen
        }

        ClickButton {
            implicitHeight: rootObj.s(32)
            buttonText: Location.city !== "" ? Location.city : I18n.t("guide.general.location.autodetect")
            buttonIcon: "󰍎"
            accentColor: ThemeBackend.surface0
            textColor: ThemeBackend.text
            cornerRadius: ThemeBackend.borderRadius
            horizontalPadding: rootObj.s(12)
            iconFontSize: rootObj.s(15)
            textFontSize: rootObj.s(12)
            onTriggered: section.tab.openLocationPopup()
        }

        bottomContent: [
            RowLayout {
                Layout.fillWidth: true
                spacing: rootObj.s(12)
                clip: true
                visible: section.tab.isLocEditOpen || opacity > 0.01
                opacity: section.tab.isLocEditOpen ? 1.0 : 0.0
                property real openProgress: section.tab.isLocEditOpen ? 1 : 0
                Layout.preferredHeight: implicitHeight * openProgress
                Behavior on opacity { NumberAnimation { duration: 250; easing.type: Easing.OutCubic } }
                Behavior on openProgress { NumberAnimation { duration: 250; easing.type: Easing.OutCubic } }

                Input {
                    id: placeInput
                    Layout.fillWidth: true
                    placeholderText: I18n.t("guide.general.location.place")
                    text: Location.place
                    baseColor: ThemeBackend.surface0
                    accentColor: ThemeBackend.mauve
                    textColor: ThemeBackend.text
                    subTextColor: ThemeBackend.subtext0
                    borderColor: Qt.alpha(ThemeBackend.surface2, 0.6)
                    cornerRadius: ThemeBackend.borderRadius
                    horizontalPadding: rootObj.s(12)
                    verticalPadding: rootObj.s(6)
                    fontPixelSize: rootObj.s(12)
                }

                ClickButton {
                    Layout.preferredHeight: rootObj.s(32)
                    buttonText: I18n.t("guide.general.location.apply")
                    accentColor: ThemeBackend.mauve
                    textColor: ThemeBackend.crust
                    cornerRadius: ThemeBackend.borderRadius
                    horizontalPadding: rootObj.s(16)
                    textFontSize: rootObj.s(12)
                    onTriggered: {
                        Location.setPlace(placeInput.text);
                        section.tab.isLocEditOpen = false;
                    }
                }
            }
        ]
    }

    SettingsRow {
        rootObj: section.tab.rootObj
        icon: "󰔏"
        title: I18n.t("guide.general.weatherunit.title") || "Weather Unit"
        description: I18n.t("guide.general.weatherunit.desc") || "Temperature scale for weather displays"

        Dropdown {
            id: weatherUnitDropdown
            implicitWidth: rootObj.s(180)
            implicitHeight: rootObj.s(32)
            options: [
                I18n.t("guide.general.weatherunit.auto"),
                I18n.t("guide.general.weatherunit.celsius"),
                I18n.t("guide.general.weatherunit.fahrenheit")
            ]
            currentIndex: Math.max(0, section.weatherUnitCodes.indexOf(Host.Config.weatherUnit))
            accentColor: ThemeBackend.mauve
            baseColor: ThemeBackend.surface0
            hoverColor: ThemeBackend.surface1
            dropdownColor: ThemeBackend.surface0
            borderColor: Qt.alpha(ThemeBackend.surface2, 0.6)
            textColor: ThemeBackend.text
            activeTextColor: ThemeBackend.crust
            cornerRadius: ThemeBackend.borderRadius
            fontPixelSize: rootObj.s(11)
            onValueChanged: function(index, value) {
                Host.Weather.setUnit(section.weatherUnitCodes[index]);
            }
        }
    }
}
