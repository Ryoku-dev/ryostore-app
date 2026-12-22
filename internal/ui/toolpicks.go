package ui

import (
	"slices"

	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
)

// toolPick is a tool chosen by hand for the page Apps and tools: what it does in one
// line, and a picture of it at work that somebody looked at.
type toolPick struct {
	name    string // what people call it
	pkg     string // its package in Arch's repositories or the AUR
	also    string // what other systems call the package, when they differ
	run     string // what to type, when it is not the package's name
	repo    string
	line    string
	picture string
}

type toolShelf struct {
	id, title string
	picks     []toolPick
}

func (p toolPick) packages() []string {
	if p.also != "" {
		return []string{p.pkg, p.also}
	}
	return []string{p.pkg}
}

func (p toolPick) command() string {
	if p.run != "" {
		return p.run
	}
	return p.pkg
}

// pickOf is the pick these packages of one name are, if they are one. The name
// alone does not say so: npm's "bat" is something else.
func pickOf(found []gpk.Result) *toolPick {
	for _, r := range found {
		if _, _, checked := toolOrigin(r.Source); !checked && r.Source != "aur" {
			continue
		}
		for _, shelf := range toolShelves {
			for _, pick := range shelf.picks {
				if slices.Contains(pick.packages(), r.Name) {
					return &pick
				}
			}
		}
	}
	return nil
}

const (
	hub = "https://github.com/"
	raw = "https://raw.githubusercontent.com/"
)

// toolShelves are the picks by what they are for. To add one: it has to be
// packaged, still looked after, and its picture has to show it at work.
var toolShelves = []toolShelf{
	{"system", "See what your computer is doing", []toolPick{
		{name: "btop", pkg: "btop", repo: hub + "aristocratos/btop", line: "Processor, memory, disks and network on one lively screen.", picture: raw + "aristocratos/btop/HEAD/Img/normal.png"},
		{name: "Flow", pkg: "flow-network-monitor-bin", run: "flow", repo: hub + "programmersd21/flow", line: "Watch your network traffic as a moving wave.", picture: raw + "programmersd21/flow/HEAD/assets/hero.png"},
		{name: "fastfetch", pkg: "fastfetch", repo: hub + "fastfetch-cli/fastfetch", line: "Your system at a glance, next to its logo.", picture: raw + "fastfetch-cli/fastfetch/HEAD/screenshots/example1.png"},
		{name: "dust", pkg: "dust", also: "du-dust", repo: hub + "bootandy/dust", line: "Shows which folders fill up your disk.", picture: raw + "bootandy/dust/HEAD/media/demo.gif"},
		{name: "duf", pkg: "duf", repo: hub + "muesli/duf", line: "How full every disk is, in a clear table.", picture: raw + "muesli/duf/HEAD/duf.png"},
		{name: "bottom", pkg: "bottom", run: "btm", repo: hub + "ClementTsang/bottom", line: "Graphs of everything your computer is doing.", picture: raw + "ClementTsang/bottom/HEAD/demos/demo.gif"},
		{name: "nvtop", pkg: "nvtop", repo: hub + "Syllo/nvtop", line: "What your graphics card is busy with.", picture: raw + "Syllo/nvtop/HEAD/screenshot/NVTOP_ex1.png"},
		{name: "bandwhich", pkg: "bandwhich", repo: hub + "imsnif/bandwhich", line: "Which program is using your connection, and with whom.", picture: raw + "imsnif/bandwhich/HEAD/res/demo.gif"},
		{name: "Trippy", pkg: "trippy", run: "trip", repo: hub + "fujiapple852/trippy", line: "Follow your traffic hop by hop to find a slow link.", picture: raw + "fujiapple852/trippy/master/assets/0.12.0/demo.gif"},
	}},
	{"files", "Find and look at files", []toolPick{
		{name: "superfile", pkg: "superfile", run: "spf", repo: hub + "yorukot/superfile", line: "A file manager with panels, previews and themes.", picture: raw + "yorukot/superfile/HEAD/website/src/assets/demo.png"},
		{name: "Yazi", pkg: "yazi", repo: hub + "sxyazi/yazi", line: "A very fast file manager that previews nearly everything."},
		{name: "fzf", pkg: "fzf", repo: hub + "junegunn/fzf", line: "Type a few letters and find anything in a list.", picture: raw + "junegunn/i/master/fzf-style-default.png"},
		{name: "bat", pkg: "bat", repo: hub + "sharkdp/bat", line: "Read a file with colours, line numbers and Git changes.", picture: "https://imgur.com/rGsdnDe.png"},
		{name: "eza", pkg: "eza", repo: hub + "eza-community/eza", line: "A file list with colours, icons and Git status.", picture: raw + "eza-community/eza/HEAD/docs/images/screenshots.png"},
		{name: "ripgrep", pkg: "ripgrep", run: "rg", repo: hub + "BurntSushi/ripgrep", line: "Search through a whole folder of text in an instant.", picture: "https://burntsushi.net/stuff/ripgrep1.png"},
		{name: "broot", pkg: "broot", repo: hub + "Canop/broot", line: "See a big folder as a tree that fits your screen.", picture: raw + "Canop/broot/HEAD/website/src/img/20241027-cows.png"},
		{name: "television", pkg: "television", run: "tv", repo: hub + "alexpasmantier/television", line: "Flip through files, text and history like channels.", picture: "https://github.com/user-attachments/assets/6255d115-3490-45ee-82cb-b3a84b2e852d"},
	}},
	{"write", "Write and present", []toolPick{
		{name: "Helix", pkg: "helix", run: "helix", repo: hub + "helix-editor/helix", line: "A modern text editor that needs no setup.", picture: raw + "helix-editor/helix/HEAD/screenshot.png"},
		{name: "micro", pkg: "micro", repo: hub + "micro-editor/micro", line: "A text editor with the shortcuts you already know.", picture: raw + "micro-editor/micro/HEAD/assets/micro-solarized.png"},
		{name: "Neovim", pkg: "neovim", run: "nvim", repo: hub + "neovim/neovim", line: "The editor you can turn into anything."},
		{name: "Glow", pkg: "glow", repo: hub + "charmbracelet/glow", line: "Read Markdown files beautifully set.", picture: "https://github.com/user-attachments/assets/c2246366-f84b-4847-b431-32a61ca07b74"},
		{name: "Typst", pkg: "typst", repo: hub + "typst/typst", line: "Write papers and reports that come out typeset.", picture: "https://user-images.githubusercontent.com/17899797/228031796-ced0e452-fcee-4ae9-92da-b9287764ff25.png"},
		{name: "presenterm", pkg: "presenterm", repo: hub + "mfontanini/presenterm", line: "Give a talk from a Markdown file.", picture: raw + "mfontanini/presenterm/HEAD/docs/src/assets/demo.gif"},
	}},
	{"git", "Work with Git", []toolPick{
		{name: "lazygit", pkg: "lazygit", repo: hub + "jesseduffield/lazygit", line: "Everything Git can do, a key press away.", picture: raw + "jesseduffield/lazygit/assets/demo/interactive_rebase-compressed.gif"},
		{name: "delta", pkg: "git-delta", run: "delta", repo: hub + "dandavison/delta", line: "Changes side by side, with real syntax colours.", picture: "https://user-images.githubusercontent.com/52205/87230973-412eb900-c381-11ea-8aec-cc200290bd1b.png"},
		{name: "GitUI", pkg: "gitui", repo: hub + "gitui-org/gitui", line: "A quick Git screen you drive with the keyboard.", picture: raw + "gitui-org/gitui/HEAD/demo.gif"},
		{name: "GitHub CLI", pkg: "github-cli", also: "gh", run: "gh", repo: hub + "cli/cli", line: "Pull requests and issues without the browser.", picture: "https://user-images.githubusercontent.com/98482/84171218-327e7a80-aa40-11ea-8cd1-5177fc2d0e72.png"},
		{name: "gh-dash", pkg: "gh-dash", repo: hub + "dlvhdr/gh-dash", line: "A dashboard for your pull requests and issues.", picture: raw + "dlvhdr/gh-dash/HEAD/docs/src/assets/overview.gif"},
	}},
	{"shell", "A better terminal", []toolPick{
		{name: "Starship", pkg: "starship", repo: hub + "starship/starship", line: "A prompt that tells you what matters right now.", picture: raw + "starship/starship/HEAD/media/demo.gif"},
		{name: "Zellij", pkg: "zellij", repo: hub + "zellij-org/zellij", line: "Split your terminal into panes and tabs that stay.", picture: raw + "zellij-org/zellij/main/assets/demo.gif"},
		{name: "fish", pkg: "fish", repo: hub + "fish-shell/fish-shell", line: "A shell that suggests what you are about to type.", picture: "https://fishshell.com/assets/img/screenshots/autosuggestion.webp"},
		{name: "Nushell", pkg: "nushell", run: "nu", repo: hub + "nushell/nushell", line: "A shell that answers in tables you can sort.", picture: "https://www.nushell.sh/frontpage/ls-example.png"},
		{name: "tealdeer", pkg: "tealdeer", run: "tldr", repo: hub + "tealdeer-rs/tealdeer", line: "Short examples in place of long manuals.", picture: raw + "tealdeer-rs/tealdeer/HEAD/docs/src/screenshot-default.png"},
		{name: "just", pkg: "just", repo: hub + "casey/just", line: "Keep a project's commands in one file and run them by name.", picture: raw + "casey/just/master/etc/screenshot.png"},
		{name: "VHS", pkg: "vhs", repo: hub + "charmbracelet/vhs", line: "Script your terminal and get a recording of it.", picture: "https://stuff.charm.sh/vhs/examples/neofetch_3.gif"},
		{name: "Gum", pkg: "gum", repo: hub + "charmbracelet/gum", line: "Menus, prompts and spinners for your own scripts.", picture: "https://stuff.charm.sh/gum/gum.png"},
	}},
	{"data", "Web, data and servers", []toolPick{
		{name: "Posting", pkg: "posting", repo: hub + "darrenburns/posting", line: "Try out web APIs, and keep the requests as files.", picture: raw + "darrenburns/posting/HEAD/docs/assets/features/jump-mode.gif"},
		{name: "VisiData", pkg: "visidata", run: "vd", repo: hub + "saulpw/visidata", line: "Open any table, however large, and explore it.", picture: "http://visidata.org/videos/freq-move-row.gif"},
		{name: "LazySQL", pkg: "lazysql", repo: hub + "jorgerojas26/lazysql", line: "Browse and edit a database from the keyboard.", picture: raw + "jorgerojas26/lazysql/HEAD/images/lazysql.png"},
		{name: "jless", pkg: "jless", repo: hub + "PaulJuliusMartinez/jless", line: "Fold and search through large JSON files.", picture: "https://jless.io/assets/jless-recording.gif"},
		{name: "lazydocker", pkg: "lazydocker", repo: hub + "jesseduffield/lazydocker", line: "Your containers, their logs and what they use.", picture: raw + "jesseduffield/lazydocker/HEAD/docs/resources/demo3.gif"},
		{name: "K9s", pkg: "k9s", repo: hub + "derailed/k9s", line: "Watch over a Kubernetes cluster from one screen.", picture: raw + "derailed/k9s/HEAD/assets/screen_po.png"},
		{name: "Browsh", pkg: "browsh", also: "browsh-bin", repo: hub + "browsh-org/browsh", line: "Browse today's web as text, pictures included.", picture: "https://media.giphy.com/media/bbsmVkYjPdOKHhMXOO/giphy.gif"},
	}},
	{"media", "Music", []toolPick{
		{name: "cava", pkg: "cava", repo: hub + "karlstav/cava", line: "Bars that dance to whatever is playing.", picture: raw + "karlstav/cava/master/example_files/cava.gif"},
		{name: "rmpc", pkg: "rmpc", repo: hub + "mierak/rmpc", line: "A music player with album covers and a visualiser.", picture: raw + "mierak/rmpc/master/assets/preview.png"},
		{name: "spotify-player", pkg: "spotify-player", run: "spotify_player", repo: hub + "aome510/spotify-player", line: "Spotify in your terminal. Needs a Premium account.", picture: "https://github.com/user-attachments/assets/8c21c1b0-5276-4a9e-b719-e0c2bd555537"},
		{name: "ncspot", pkg: "ncspot", repo: hub + "hrkfdn/ncspot", line: "A light Spotify player. Needs a Premium account.", picture: raw + "hrkfdn/ncspot/HEAD/images/screenshot.png"},
		{name: "musikcube", pkg: "musikcube", also: "musikcube-bin", repo: hub + "clangen/musikcube", line: "Plays your own music library, and streams it.", picture: raw + "clangen/clangen-projects-static/master/musikcube/screenshots/windows.png"},
		{name: "cmus", pkg: "cmus", repo: hub + "cmus/cmus", line: "A small, quick player for a large collection.", picture: "https://cmus.github.io/cmus-2.4.3-osx.png"},
	}},
	{"fun", "Just for fun", []toolPick{
		{name: "cbonsai", pkg: "cbonsai", repo: "https://gitlab.com/jallbrit/cbonsai", line: "Grow a bonsai tree while you wait.", picture: "https://i.imgur.com/rnqJx3P.gif"},
		{name: "cmatrix", pkg: "cmatrix", repo: hub + "abishekvashok/cmatrix", line: "Green letters falling down your screen.", picture: raw + "abishekvashok/cmatrix/HEAD/data/img/capture_bold_font.png"},
		{name: "Asciiquarium", pkg: "asciiquarium", repo: hub + "cmatsuoka/asciiquarium", line: "An aquarium in your terminal.", picture: "https://robobunny.com/projects/asciiquarium/screenshot.png"},
		{name: "Nyancat", pkg: "nyancat", repo: hub + "klange/nyancat", line: "The cat, the rainbow, for as long as you like.", picture: "http://nyancat.dakko.us/nyancat.png"},
		{name: "genact", pkg: "genact", repo: hub + "svenstaro/genact", line: "Look very busy without doing anything.", picture: raw + "svenstaro/genact/HEAD/gifs/cc.gif"},
		{name: "sssnake", pkg: "sssnake", repo: hub + "AngelJumbo/sssnake", line: "Snake, or a snake that plays itself as a screensaver.", picture: "https://img.youtube.com/vi/I1QOw_iDIB8/hqdefault.jpg"},
	}},
}
