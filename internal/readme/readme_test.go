package readme

import (
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const sample = `<!-- hidden -->
<p align="center"><a href="https://ads.example.com/x"><img src="https://ads.example.com/warp.png"></a></p>
<h1 align="center">lazygit</h1>

[![Build](https://img.shields.io/badge/x.svg)](https://ci.example.com) [![Shot](docs/shot.png)](docs/shot.png)

[Features](#features) • [Installation](#installation)

A simple **terminal UI** for _git_ commands, with ` + "`rebase --onto`" + ` and
snake_case_names &amp; [links](https://example.com/a_(b)).

![demo](../assets/demo/commit.gif) <img src="https://github.com/somebody.png" width="60"> ![root](/docs/root.png)
<img width="600" src="https://github.com/jesseduffield/lazygit/blob/master/docs/two.png?raw=true"/>

| a | b |
|---|---|

## Installation

` + "```sh\nbrew install lazygit\n```" + `

### On Arch

pacman -S lazygit

Features
--------

- :rocket: Stage *lines*
  on two rows
1. [` + "`Rebase`" + `](#rebase): **move (` + "`-i`" + `)**

> [!NOTE]
> Read this.

` + "```\nlazygit --help\n```" + `

![ref][shot]

## License

MIT

[shot]: https://example.com/shot.webp
`

func TestParse(t *testing.T) {
	repo, ok := ParseRepo("https://github.com/jesseduffield/lazygit/tree/master")
	if !ok || repo.Name != "lazygit" {
		t.Fatalf("repo = %+v, %v", repo, ok)
	}
	base, _ := url.Parse(repo.raw())
	page := Parse(sample, base, repo)
	want := []Block{
		{Kind: Text, Text: "A simple terminal UI for git commands, with rebase --onto and snake_case_names & links."},
		{Kind: Heading, Text: "Features"},
		{Kind: Bullet, Text: "Stage lines on two rows"},
		{Kind: Bullet, Text: "Rebase: move (-i)"},
		{Kind: Text, Text: "Read this."},
		{Kind: Code, Text: "lazygit --help", Lines: []Line{{Command: "lazygit --help"}}},
	}
	for i := range page.Blocks {
		page.Blocks[i].level = 0
	}
	if !reflect.DeepEqual(page.Blocks, want) {
		t.Errorf("blocks:\n%+v\nwant\n%+v", page.Blocks, want)
	}
	const raw = "https://raw.githubusercontent.com/jesseduffield/lazygit/"
	pictures := []string{raw + "HEAD/docs/shot.png", raw + "assets/demo/commit.gif", raw + "HEAD/docs/root.png", raw + "master/docs/two.png", "https://example.com/shot.webp"}
	if !slices.Equal(page.Pictures, pictures) {
		t.Errorf("pictures:\n%q\nwant\n%q", page.Pictures, pictures)
	}
}

func TestParseStopsBeforeAPageGetsTooLong(t *testing.T) {
	base, _ := url.Parse("https://raw.githubusercontent.com/a/b/HEAD/")
	page := Parse(strings.Repeat("Many words here.\n\n", 400), base, Repo{Name: "b"})
	if !page.Cut || len(page.Blocks) > keptBlocks {
		t.Errorf("cut %v with %d blocks", page.Cut, len(page.Blocks))
	}
}

func TestParseRepoOnlyKnowsSourceHosts(t *testing.T) {
	for _, page := range []string{"", "https://neovim.io", "https://github.com/sharkdp", "file:///github.com/a/b", "https://github.com.evil.example/a/b"} {
		if r, ok := ParseRepo(page); ok {
			t.Errorf("%q is not a repository, got %+v", page, r)
		}
	}
}

// How to use a tool comes out on its own, with what is typed told apart from
// what is said about it and what it prints.
func TestTheWayToUseItIsLiftedOut(t *testing.T) {
	base, _ := url.Parse("https://raw.githubusercontent.com/svenstaro/genact/HEAD/")
	page := Parse(`# genact
A nonsense activity generator.

## Installation
`+"```\ncargo install genact\n```"+`

## Running
Without options it plays everything.

    ./genact -h

`+"```sh\n# only this one\ngenact -m cc\n\ngenact \\\n  --speed-factor 2   # faster\n```"+`

`+"```console\n$ genact --list-modules\nbootlog\ncargo\n```"+`

## Configuration
`+"```toml\n# colours\ntheme = 'dark'\n```"+`
`, base, Repo{Host: "github.com", Owner: "svenstaro", Name: "genact"})
	if len(page.Usage) != 4 || !slices.Equal(page.Usage[1].Lines, []Line{{Command: "genact -h"}}) || page.Usage[0].Text != "Without options it plays everything." {
		t.Fatalf("usage: %+v", page.Usage)
	}
	if got, want := page.Usage[2].Lines, []Line{{Note: "only this one", Command: "genact -m cc"}, {Note: "faster", Command: "genact --speed-factor 2"}}; !slices.Equal(got, want) {
		t.Errorf("lines %+v, want %+v", got, want)
	}
	if got, want := page.Usage[3].Lines, []Line{{Command: "genact --list-modules", Output: "bootlog\ncargo"}}; !slices.Equal(got, want) {
		t.Errorf("lines %+v, want %+v", got, want)
	}
	for _, b := range page.Blocks {
		if len(b.Lines) > 0 {
			t.Errorf("a settings file became commands: %+v", b.Lines)
		}
	}
	if len(page.Blocks) != 3 {
		t.Errorf("the rest: %+v", page.Blocks)
	}
}

func TestHelpTextIsATable(t *testing.T) {
	page := Parse("# tool\n\nWhat it is, in a line.\n\n## Usage\n\n```\nA generator\n\nUsage: tool [OPTIONS]\n\nOptions:\n  -l, --list             List them\n  -m, --modules <NAME>   Run these [possible values: a,\n                         b, c]\n      --print\n          Print it\n  -h, --help             Print help\n```\n", nil, Repo{Host: "github.com", Owner: "o", Name: "tool"})
	var got []Option
	for _, b := range append(page.Usage, page.Blocks...) {
		got = append(got, b.Options...)
	}
	want := []Option{{"", "A generator"}, {"", "Usage"}, {"tool [OPTIONS]", ""}, {"", "Options"}, {"-l, --list", "List them"},
		{"-m, --modules <NAME>", "Run these [possible values: a, b, c]"}, {"--print", "Print it"}, {"-h, --help", "Print help"}}
	if !slices.Equal(got, want) {
		t.Errorf("options = %q", got)
	}
}
