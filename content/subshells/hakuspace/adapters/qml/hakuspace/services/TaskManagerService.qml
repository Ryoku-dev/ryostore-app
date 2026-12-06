pragma Singleton
import QtQuick
import shell.services as Ryoku

// Ryoku adapter for upstream services/TaskManagerService.qml. Upstream streams
// JSONL telemetry from task_manager_monitor.py and signals processes through
// task_manager_ctl.py. Here the numbers are Ryoku's shared samplers (Sysinfo for
// CPU, memory, swap, disk and network; StatsFeed for the GPU), claimed only
// while a Task Manager view is loaded, and reshaped into upstream's snapshot
// (schema 1) so its views are unchanged. What Ryoku does not publish stays
// empty and the views already say "Unavailable" for it: per-core frequency,
// per-device disk and interface tables, and the process table. Without a
// process list there is nothing to signal, so End/Kill report that.
QtObject {
    id: root
    property int subscribers: 0
    property string handoffScreenName: ""
    readonly property bool active: subscribers > 0 && AppState.shellBackend === "hikai"
    readonly property bool collectorRunning: active
    readonly property int collectorPid: 0
    readonly property bool monitorRestartPending: false
    readonly property bool monitorStopPending: false
    readonly property bool monitorFailed: false
    property var processes: []
    property real processTimestamp: -1
    property var history: []
    readonly property int historyWindowMs: 60000
    property int intervalMs: 2000

    onActiveChanged: {
        Ryoku.Sysinfo.setActive("hakuspace-task-manager", active)
        Ryoku.StatsFeed.setActive("hakuspace-task-manager", active)
        if (!active) {
            finishHandoff()
            history = []
            actionError = ""; actionStatus = ""
        }
    }
    Component.onDestruction: {
        Ryoku.Sysinfo.setActive("hakuspace-task-manager", false)
        Ryoku.StatsFeed.setActive("hakuspace-task-manager", false)
    }

    readonly property var monitor: Ryoku.Sysinfo.monitor
    readonly property int sampleSeq: monitor.sampleCount
    readonly property real gib: 1073741824
    readonly property var snapshot: {
        if (!active || sampleSeq <= 0) return ({})
        var m = root.monitor
        var cores = (m.coreLoads || []).map(value => Number(value))
        var memoryTotal = m.memoryTotalGiB * gib
        var memoryUsed = m.memoryUsedGiB * gib
        var gpuAvailable = Ryoku.StatsFeed.gpuAvailable
        return {
            schema: 1, seq: sampleSeq, monotonicMs: Date.now(), processMonotonicMs: -1,
            cpu: {available: m.cpuAvailable, warmingUp: !m.cpuAvailable, usage: m.cpuAvailable ? m.cpuPercent : null,
                cores: cores, logicalCount: m.coreCount || cores.length,
                load: m.loadAverage > 0 ? [m.loadAverage] : [],
                frequencyHighestMHz: m.cpuFrequencyGhz > 0 ? Math.round(m.cpuFrequencyGhz * 1000) : null,
                temperatureC: m.cpuTempAvailable ? m.cpuTemp : null, name: m.cpuName},
            memory: {available: m.memoryAvailable && memoryTotal > 0, total: memoryTotal, used: memoryUsed,
                availableBytes: Math.max(0, memoryTotal - memoryUsed), percent: m.memoryAvailable ? m.memoryPercent : null,
                swapUsed: m.swapUsedGiB * gib, swapTotal: m.swapTotalGiB * gib},
            gpus: gpuAvailable || m.gpuMemoryAvailable ? [{id: "0", name: m.gpuName || "GPU", backend: "ryoku",
                status: gpuAvailable ? "available" : "unavailable", available: gpuAvailable,
                usage: gpuAvailable ? Ryoku.StatsFeed.gpuPct : null,
                temperatureC: Ryoku.StatsFeed.gpuTempC > 0 ? Ryoku.StatsFeed.gpuTempC : null,
                powerW: Ryoku.StatsFeed.gpuPowerW > 0 ? Ryoku.StatsFeed.gpuPowerW : null,
                memoryUsed: m.gpuMemoryAvailable ? m.gpuMemoryUsedGiB * gib : null,
                memoryTotal: m.gpuMemoryAvailable ? m.gpuMemoryTotalGiB * gib : null}] : [],
            disks: {readBps: m.diskAvailable ? m.diskReadBytesPerSec : null, writeBps: m.diskAvailable ? m.diskWriteBytesPerSec : null,
                devices: [], mounts: m.storageTotalGiB > 0 ? [{target: "/", source: "root", fstype: "",
                    used: m.storageUsedGiB * gib, available: (m.storageTotalGiB - m.storageUsedGiB) * gib,
                    total: m.storageTotalGiB * gib, percent: m.storageUsedGiB / m.storageTotalGiB * 100}] : []},
            network: {all: {name: "All", rxBps: m.networkRxBytesPerSec, txBps: m.networkTxBytesPerSec},
                interfaces: [], defaultInterface: m.networkInterface || "All"}
        }
    }
    readonly property var cpu: snapshot.cpu || ({})
    readonly property var memory: snapshot.memory || ({})
    readonly property var gpus: snapshot.gpus || []
    readonly property var disks: snapshot.disks || ({})
    readonly property var network: snapshot.network || ({})
    readonly property bool ready: active && !!snapshot.seq
    readonly property bool warmingUp: !ready || !!cpu.warmingUp
    property string error: ""
    property string actionError: ""
    property string actionStatus: ""
    readonly property bool actionBusy: false

    onSampleSeqChanged: {
        if (!ready) return
        var t = snapshot.monotonicMs
        history = history.concat([{t: t, cpu: cpu.usage, gpu: gpus.length ? gpus[0].usage : null, memory: memory.percent,
            rx: network.all.rxBps, tx: network.all.txBps, read: disks.readBps, write: disks.writeBps}])
            .filter(sample => sample.t >= t - historyWindowMs).slice(-800)
    }

    function acquire() { subscribers++ }
    function release() { subscribers = Math.max(0, subscribers - 1) }
    function beginHandoff(screenName) {
        if (!screenName) return
        if (handoffScreenName) { handoffScreenName = screenName; return }
        handoffScreenName = screenName
        acquire()
    }
    function finishHandoff(screenName) {
        if (!handoffScreenName || (screenName && handoffScreenName !== screenName)) return
        handoffScreenName = ""
        release()
    }
    // Ryoku's samplers keep their own cadence (1.5 s); the requested interval is kept for the views.
    function setIntervalMs(ms) {
        if (!Number.isFinite(ms)) return
        intervalMs = Math.max(100, Math.min(2000, Math.round(ms / 100) * 100))
    }
    function sendSignal(process, name) {
        actionStatus = "unavailable"
        actionError = "Ryoku publishes no process list"
        return false
    }
    function status() {
        return {active: active, ready: ready, subscribers: subscribers, collectorRunning: collectorRunning,
            collectorPid: 0, seq: snapshot.seq || 0, monotonicMs: snapshot.monotonicMs || 0, intervalMs: intervalMs,
            restartPending: false, failed: false, processCount: 0, historyCount: history.length,
            handoffScreenName: handoffScreenName, error: error, actionError: actionError}
    }
}
