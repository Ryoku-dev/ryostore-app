// this file is used to index all searchable items in the settings tab

import QtQuick
import "../../../theme"
import "../../../services"

QtObject {
    // Array of searchable items
    // { label, keywords, section (int), subSection (string), subLabel (string), icon: (string/url), isIcon (bool) }

    // IMPORTANT: about the keywords,
    // it will try to guess what users would want to search, not the feature name only

    // Main Sections:
    // 0: Network, 1: Bluetooth, 2: Mixer, 5: Theme, 7: System, 9: 0xta, as SettingsTab numbers them
    // (upstream's list ran one behind for Theme, System and Ambxst; the
    // sections Ryoku owns are not listed)
    
    property var dynamicItems: []

    readonly property var staticItems: [

        // --- Network ---
        { label: I18n.t("settings.network"), keywords: "internet wifi connection ethernet ip", section: 0, subSection: "", subLabel: "", icon: Icons.wifiHigh, isIcon: true },

        // --- Bluetooth ---
        { label: I18n.t("settings.bluetooth"), keywords: "devices pairing connect", section: 1, subSection: "", subLabel: "", icon: Icons.bluetooth, isIcon: true },

        // --- Mixer ---
        { label: I18n.t("settings.audio_mixer"), keywords: "sound volume output input mic speaker", section: 2, subSection: "", subLabel: "", icon: Icons.faders, isIcon: true },

        // --- Theme ---
        { label: I18n.t("settings.theme"), keywords: "appearance look style customize", section: 5, subSection: "", subLabel: I18n.t("settings.theme"), icon: Icons.paintBrush, isIcon: true },

        // Theme > General
        { label: I18n.t("settings.theme.wallpapers"), keywords: "background image picture desktop", section: 5, subSection: "general", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.general"), icon: Icons.image, isIcon: true },
        { label: I18n.t("settings.theme.tint_icons"), keywords: "color icons tint monochrome", section: 5, subSection: "general", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.general"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.enable_corners"), keywords: "rounded corners radius screen", section: 5, subSection: "general", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.general"), icon: Icons.cornersOut, isIcon: true },
        { label: I18n.t("settings.theme.animation_duration"), keywords: "speed fast slow transition", section: 5, subSection: "general", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.general"), icon: Icons.clock, isIcon: true },
        { label: I18n.t("settings.theme.ui_font"), keywords: "typography text family size", section: 5, subSection: "general", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.general"), icon: Icons.textT, isIcon: true },
        { label: I18n.t("settings.theme.roundness"), keywords: "radius border curve", section: 5, subSection: "general", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.general"), icon: Icons.circle, isIcon: true },

        // Theme > Shadow
        { label: I18n.t("settings.theme.shadow_opacity"), keywords: "darkness alpha transparency", section: 5, subSection: "shadow", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.shadow"), icon: Icons.drop, isIcon: true },
        { label: I18n.t("settings.theme.shadow_blur"), keywords: "softness diffusion", section: 5, subSection: "shadow", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.shadow"), icon: Icons.drop, isIcon: true },
        { label: I18n.t("settings.theme.shadow_offset"), keywords: "position x y direction", section: 5, subSection: "shadow", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.shadow"), icon: Icons.arrowsOutSimple, isIcon: true },

        // Theme > Colors
        { label: I18n.t("settings.theme.color_scheme"), keywords: "palette variant light dark", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.color_variant"), keywords: "background popup internal bar pane", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.background_variant"), keywords: "wallpaper desktop color", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.popup_variant"), keywords: "dialog modal color", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.internal_bg_variant"), keywords: "inside background color", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.bar_bg_variant"), keywords: "taskbar panel color", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.pane_variant"), keywords: "sidebar panel color", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("theme.gradient_mode"), keywords: "linear radial halftone", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("theme.item_color"), keywords: "overbackground surface", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.color_opacity"), keywords: "alpha transparency", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.color_border"), keywords: "stroke outline", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("theme.gradient_stops"), keywords: "color position stops", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.theme.gradient_angle"), keywords: "direction rotation degrees", section: 5, subSection: "colors", subLabel: I18n.t("settings.theme") + " > " + I18n.t("settings.theme.colors"), icon: Icons.palette, isIcon: true },

        
        // --- System ---
        { label: I18n.t("settings.system"), keywords: "hardware info resources cpu ram", section: 7, subSection: "", subLabel: I18n.t("settings.system"), icon: Icons.circuitry, isIcon: true },

        // System > Prefixes
        { label: I18n.t("settings.system.prefixes"), keywords: "shortcuts launcher quick actions", section: 7, subSection: "prefixes", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.prefixes"), icon: Icons.keyboard, isIcon: true },
        { label: I18n.t("settings.system.clipboard_prefix"), keywords: "cc copy paste launcher", section: 7, subSection: "prefixes", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.prefixes"), icon: Icons.keyboard, isIcon: true },
        { label: I18n.t("settings.system.emoji_prefix"), keywords: "ee picker launcher", section: 7, subSection: "prefixes", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.prefixes"), icon: Icons.keyboard, isIcon: true },
        { label: I18n.t("settings.system.wallpapers_prefix"), keywords: "ww background launcher", section: 7, subSection: "prefixes", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.prefixes"), icon: Icons.keyboard, isIcon: true },

        // System > Weather
        { label: I18n.t("settings.system.temperature_unit"), keywords: "celsius fahrenheit scale", section: 7, subSection: "weather", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.weather"), icon: Icons.thermometer, isIcon: true },

        // System > Performance
        { label: I18n.t("settings.system.battery_low_threshold"), keywords: "battery low alert notification percentage charge", section: 7, subSection: "performance", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.performance"), icon: Icons.batteryLow, isIcon: true },
        { label: I18n.t("settings.system.blur_transition"), keywords: "animation speed performance effect", section: 7, subSection: "performance", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.performance"), icon: Icons.lightning, isIcon: true },
        { label: I18n.t("settings.system.window_preview"), keywords: "thumbnail overview alt-tab", section: 7, subSection: "performance", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.performance"), icon: Icons.windowsLogo, isIcon: true },
        { label: I18n.t("settings.system.wavy_line"), keywords: "animated wave effect performance", section: 7, subSection: "performance", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.performance"), icon: Icons.lightning, isIcon: true },
        { label: I18n.t("settings.system.pause_wallpapers_fullscreen"), keywords: "wallpaper video animated fullscreen game mode pause performance", section: 7, subSection: "performance", subLabel: I18n.t("settings.system") + " > " + I18n.t("settings.system.performance"), icon: Icons.lightning, isIcon: true },

        // --- Ambxst / Shell ---
        { label: "0xta", keywords: "about info credits version shell", section: 9, subSection: "", subLabel: "", icon: Qt.resolvedUrl("../../../../assets/ryoku/logo-mark.svg"), isIcon: false },

        // Ambxst > Bar
        { label: I18n.t("settings.shell.bar_entry"), keywords: "panel taskbar top bottom", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.bar_position"), keywords: "top bottom left right edge", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.launcher_icon"), keywords: "logo symbol path", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.launcher_icon_tint"), keywords: "color theme", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.shell.launcher_icon_full_tint"), keywords: "monochrome color", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.palette, isIcon: true },
        { label: I18n.t("settings.shell.launcher_icon_size"), keywords: "width height pixels", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.pill_style"), keywords: "squished roundness radius bar", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.firefox_player"), keywords: "browser media music", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.bar_autohide"), keywords: "autohide hide show reveal", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.pinned_on_startup"), keywords: "show visible default", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.hover_to_reveal"), keywords: "mouse show hide edge", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.hover_region_height"), keywords: "pixels trigger area", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.show_pin_button"), keywords: "toggle pin unpin", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.available_on_fullscreen"), keywords: "overlay game video", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.show_running_indicators"), keywords: "dots active apps", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.show_overview_button"), keywords: "workspace switcher", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.bar_screens"), keywords: "monitor display eDP", section: 9, subSection: "bar", subLabel: "0xta" + " > " + I18n.t("settings.shell.bar"), icon: Icons.layout, isIcon: true },

        // Ambxst > Notch
        { label: I18n.t("settings.shell.notch_entry"), keywords: "island dynamic island center", section: 9, subSection: "notch", subLabel: "0xta" + " > " + I18n.t("settings.shell.notch"), icon: Icons.layout, isIcon: true },

        // Ambxst > Workspaces
        { label: I18n.t("settings.shell.workspaces_entry"), keywords: "virtual desktop spaces", section: 9, subSection: "workspaces", subLabel: "0xta" + " > " + I18n.t("settings.shell.workspaces"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.workspaces_shown"), keywords: "number count visible", section: 9, subSection: "workspaces", subLabel: "0xta" + " > " + I18n.t("settings.shell.workspaces"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.show_app_icons"), keywords: "application thumbnail workspace", section: 9, subSection: "workspaces", subLabel: "0xta" + " > " + I18n.t("settings.shell.workspaces"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.always_show_numbers"), keywords: "workspace label index", section: 9, subSection: "workspaces", subLabel: "0xta" + " > " + I18n.t("settings.shell.workspaces"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.show_numbers"), keywords: "workspace label index", section: 9, subSection: "workspaces", subLabel: "0xta" + " > " + I18n.t("settings.shell.workspaces"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.dynamic_workspaces"), keywords: "auto add remove flexible", section: 9, subSection: "workspaces", subLabel: "0xta" + " > " + I18n.t("settings.shell.workspaces"), icon: Icons.squaresFour, isIcon: true },

        // Ambxst > Overview
        { label: I18n.t("settings.shell.overview_entry"), keywords: "expose mission control windows", section: 9, subSection: "overview", subLabel: "0xta" + " > " + I18n.t("settings.shell.overview"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.overview_rows"), keywords: "grid layout vertical", section: 9, subSection: "overview", subLabel: "0xta" + " > " + I18n.t("settings.shell.overview"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.overview_columns"), keywords: "grid layout horizontal", section: 9, subSection: "overview", subLabel: "0xta" + " > " + I18n.t("settings.shell.overview"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.overview_scale"), keywords: "zoom size preview", section: 9, subSection: "overview", subLabel: "0xta" + " > " + I18n.t("settings.shell.overview"), icon: Icons.squaresFour, isIcon: true },
        { label: I18n.t("settings.shell.overview_workspace_spacing"), keywords: "gap margin distance", section: 9, subSection: "overview", subLabel: "0xta" + " > " + I18n.t("settings.shell.overview"), icon: Icons.squaresFour, isIcon: true },

        // Ambxst > Dock
        { label: I18n.t("settings.shell.dock_entry"), keywords: "taskbar launcher apps favorites", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_enabled"), keywords: "show hide toggle", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_mode"), keywords: "default floating integrated style", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_position"), keywords: "left bottom right edge", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_height"), keywords: "size thickness pixels", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_icon_size"), keywords: "width height pixels apps", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_spacing"), keywords: "gap between icons", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_margin"), keywords: "edge distance offset", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_hover_region_height"), keywords: "trigger area pixels", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },
        { label: I18n.t("settings.shell.dock_pinned_on_startup"), keywords: "show visible default", section: 9, subSection: "dock", subLabel: "0xta" + " > " + I18n.t("settings.shell.dock"), icon: Icons.layout, isIcon: true },

        // Ambxst > Lockscreen
        { label: I18n.t("settings.shell.lockscreen_entry"), keywords: "lock screen password login", section: 9, subSection: "lockscreen", subLabel: "0xta" + " > " + I18n.t("settings.shell.lockscreen"), icon: Icons.lock, isIcon: true },

        // Ambxst > System
        { label: I18n.t("settings.shell.system_entry"), keywords: "config settings ambxst", section: 9, subSection: "system", subLabel: "0xta" + " > " + I18n.t("settings.shell.system"), icon: Icons.circuitry, isIcon: true }
    ]

    property var items: staticItems.concat(dynamicItems)

    function addDynamicItems(newItems) {
        // Simple deduplication based on label + section
        let currentLabels = new Set(items.map(i => i.section + ":" + i.label));
        let uniqueNew = [];
        
        for (let i = 0; i < newItems.length; i++) {
            let item = newItems[i];
            let key = item.section + ":" + item.label;
            if (!currentLabels.has(key)) {
                uniqueNew.push(item);
                currentLabels.add(key);
            }
        }
        
        if (uniqueNew.length > 0) {
            dynamicItems = dynamicItems.concat(uniqueNew);
        }
    }
}
