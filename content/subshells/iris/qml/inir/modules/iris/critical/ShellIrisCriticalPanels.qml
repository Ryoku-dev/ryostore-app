pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Quickshell.Io
import inir.modules.background.widgets
import inir.services
import inir.modules.common
import inir.modules.iris.bar
import inir.modules.iris.frame

Item {
    id: root
    property var waveHosts: ({})
    function registerWave(name, widget): void {
        const hosts = Object.assign({}, waveHosts)
        if (widget) hosts[name] = widget
        else delete hosts[name]
        waveHosts = hosts
    }
    IpcHandler {
        target: "shimaWave"
        function state(): string {
            return JSON.stringify(Object.keys(root.waveHosts).map(name => root.waveHosts[name].diagnostics()))
        }
    }

    component CriticalPanelLoader: LazyLoader {
        required property string identifier
        property bool extraCondition: true
        active: Config.ready
            && (Config.options?.enabledPanels ?? []).includes(identifier)
            && extraCondition
    }

    LazyLoader {
        active: Config.ready
        component: IrisReservations {}
    }

    Variants {
        model: Quickshell.screens
        delegate: Scope {
            id: output
            required property var modelData
            readonly property var organic: Config.options?.background?.edgeWidgets?.organic ?? ({})
            readonly property string mode: String(Config.options?.iris?.surround?.music ?? "frame")
            readonly property bool allowed: Config.ready && Boolean(organic.enable)
                && (Config.options?.enabledPanels ?? []).includes("irisBar")
                && (mode === "widget" || mode === "both")
                && ((organic.screenList ?? []).length === 0 || organic.screenList.includes(modelData.name))
            LazyLoader {
                active: output.allowed
                component: PanelWindow {
                    id: edgeWindow
                    screen: output.modelData
                    anchors { top: true; bottom: true; left: true; right: true }
                    color: "transparent"
                    exclusionMode: ExclusionMode.Ignore
                    exclusiveZone: 0
                    WlrLayershell.layer: WlrLayer.Bottom
                    WlrLayershell.namespace: "quickshell:shima-organic-edge"
                    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
                    mask: Region {}
                    visible: edge.renderAllowed
                    OrganicEdgeWidget {
                        id: edge
                        anchors.fill: parent
                        screenName: output.modelData.name
                        Component.onCompleted: root.registerWave(screenName, edge)
                        Component.onDestruction: root.registerWave(screenName, null)
                    }
                }
            }
        }
    }

    CriticalPanelLoader {
        identifier: "irisBar"
        component: IrisBar {}
    }

}
