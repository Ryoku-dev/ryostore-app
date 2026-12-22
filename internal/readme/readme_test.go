package readme

import (
	"net/url"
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
		{Text, "A simple terminal UI for git commands, with rebase --onto and snake_case_names & links."},
		{Heading, "Features"},
		{Bullet, "Stage lines on two rows"},
		{Bullet, "Rebase: move (-i)"},
		{Text, "Read this."},
		{Code, "lazygit --help"},
	}
	if !slices.Equal(page.Blocks, want) {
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
