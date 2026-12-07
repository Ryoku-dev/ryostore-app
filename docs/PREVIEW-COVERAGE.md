# Preview artwork coverage

User-supplied captures are stored at original resolution in content/media.
The embedded artwork map (`internal/desktopcatalog/artwork.json`) uses exact installable part IDs. Unmapped parts of
a curated collection deliberately have no preview rather than unrelated art.

| Collection | Gallery | Covered components | Still needed |
| --- | --- | --- | --- |
| Arcane | 4 screenshots | Bar, instruments, Grimoire, settings | Letters notifications, wallpaper picker |
| Glasspane | 4 screenshots | Taskbar, widgets, settings | Start launcher, notifications |
| 0xta | 4 screenshots | Bar, lock screen, sidebar | Clipboard, dock, launcher, notification popup, OSD, overview, power menu, recording, settings, wallpaper picker; themes/presets |
| Chroma | 2 screenshots | Bar | Themes/presets |
| Gokko | 4 screenshots | Bar, widgets, control center, wallpaper picker | Clipboard, dock, Spotlight, lock screen, OSD, window switcher; themes/presets |
| Orbit | 1 screenshot | Bar | Theme/preset |
| Shima | 2 screenshots | Bar, desktop widgets | Cheatsheet, dock, Spotlight, OSD, authentication, session menu; themes/presets |
| Sukunabikona | 2 screenshots | Bar (horizontal and sidebar layouts) | Themes/presets, if applicable |
| Caelestia | 4 screenshots | Collection | Launcher, recording; themes/presets |
| Dynamic Island | 3 screenshots | Bar, launcher | Notification banner; themes/presets |
| end-4-PC | 3 screenshots | Bar, widgets, workspace overview | Clipboard, dock, launcher, lock screen, notifications, OSD, authentication, session menu, settings, sidebar, wallpaper picker; themes/presets |
| HakuSpace | 2 screenshots | Bar | Remaining components; themes/presets |
| Minflair | 5 screenshots | Bar, settings | Remaining components; themes/presets |
| Tansu | 5 screenshots | Bar, widgets, phone launcher, lock screen, wallpaper picker | Remaining components; themes/presets |

PR #2 (Coolguy0405 / Fraxity, 86d90a72) supplied the supplemental artwork.
User captures remain the primary previews for Chroma, Gokko and 0xta.
The overlapping PR desktop images and Gokko control center/system-info views
were omitted. Existing Caelestia, HakuSpace and Minflair captures replace
placeholder gallery selections without deleting installer-owned assets.
The end-4-PC workspace overview and calendar widget captures are named for
their actual contents rather than the original PR filenames.

Gokko's menu-bar settings capture is part of its main gallery, as settings
is not separately indexed in the current catalogue. Chroma's profile window
is likewise shown as desktop context, not as a separate component.

Glasspane's keyboard shortcuts capture is part of its collection gallery;
it is not currently a separately installable catalogue entry.

Other collections retain their existing artwork until their captures arrive.
