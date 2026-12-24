package ui

import (
	"io"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/readme"
)

// commandLines are commands under each other, each with what it does over it,
// what it answers under it, and a button that copies it.
func (a *App) commandLines(gtx layout.Context, lines []readme.Line) layout.Dimensions {
	return codeBox(gtx, 0, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		rows := make([]layout.FlexChild, 0, 2*len(lines))
		for i, line := range lines {
			if i > 0 {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = max(1, gtx.Dp(1))
					paint.FillShape(gtx.Ops, colors.line, clip.Rect{Max: gtx.Constraints.Min}.Op())
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 9, Bottom: 9, Left: 14, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.commandLine(gtx, line) })
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (a *App) commandLine(gtx layout.Context, line readme.Line) layout.Dimensions {
	mono := func(text string, size unit.Sp, dim bool) layout.Widget {
		l := label(a.theme, size, text, choose(dim, colors.subtle, colors.bright))
		l.Font = sharedTheme.T.Mono.Face
		return l.Layout
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if line.Note == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 4}.Layout(gtx, label(a.theme, 13, line.Note, colors.subtle).Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if line.Command == "" {
				return layout.Dimensions{}
			}
			copied := a.managementControl("copy", line.Command)
			if copied.Clicked(gtx) {
				gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(line.Command))})
				a.notify(gtx.Now, i18n.T("Copied. Paste it in a terminal."), nil)
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, mono(line.Command, 13, false)),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(small(copied, i18n.T("Copy"), false)),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if line.Output == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4, Right: 8}.Layout(gtx, mono(line.Output, 12, true))
		}),
	)
}

// optionTable is a tool's own help in two columns that fit the page.
func (a *App) optionTable(gtx layout.Context, options []readme.Option) layout.Dimensions {
	return codeBox(gtx, 14, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		rows := make([]layout.FlexChild, len(options))
		for i, o := range options {
			rows[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if o.Name == "" {
					return layout.Inset{Top: unit.Dp(choose(i == 0, 0, 12)), Bottom: 4}.Layout(gtx, label(a.theme, 13, o.Says, colors.subtle).Layout)
				}
				name := label(a.theme, 12, o.Name, colors.bright)
				name.Font = sharedTheme.T.Mono.Face
				return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if o.Says == "" {
						return name.Layout(gtx)
					}
					return layout.Flex{}.Layout(gtx,
						layout.Flexed(0.42, name.Layout),
						layout.Rigid(layout.Spacer{Width: 14}.Layout),
						layout.Flexed(0.58, label(a.theme, 13, o.Says, colors.bright).Layout),
					)
				})
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// starts is what to type to start a tool: known for a pick, else the command its
// project shows that has the package's or the project's name. "" is not known.
func (p toolPage) starts() string {
	if p.picked() {
		return p.pick.command()
	}
	r, _ := p.source()
	names := []string{r.Name, p.name, p.repo.Name}
	for _, blocks := range [][]readme.Block{p.text.Usage, p.text.Blocks} {
		for _, b := range blocks {
			for _, line := range b.Lines {
				first, _, _ := strings.Cut(line.Command, " ")
				for _, name := range names {
					if first != "" && strings.EqualFold(first, name) {
						return first
					}
				}
			}
		}
	}
	return ""
}

// toolUsage is how to use a tool once it is here: what starts it, then what its
// project says about that.
func (a *App) toolUsage(gtx layout.Context, shown toolPage) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return a.ruledSectionHead(gtx, i18n.T("How to use it"), "")
	})}
	if start := shown.starts(); start != "" && !startsWith(shown.text.Usage, start) {
		children = append(children, readable(14, func(gtx layout.Context) layout.Dimensions {
			return a.commandLines(gtx, []readme.Line{{Note: i18n.T("Type this in a terminal to start it"), Command: start}})
		})...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append(children, a.readmeBlocks(shown.text.Usage)...)...)
}

// startsWith is whether the first command of a text is the bare start of a tool.
func startsWith(blocks []readme.Block, start string) bool {
	for _, b := range blocks {
		if len(b.Lines) > 0 {
			return b.Lines[0].Command == start
		}
	}
	return false
}

// readable is a part of a text, no wider than is easy to read, gap under the one before.
func readable(gap unit.Dp, w layout.Widget) []layout.FlexChild {
	return []layout.FlexChild{layout.Rigid(layout.Spacer{Height: gap}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
		gtx.Constraints.Min.X = 0
		return w(gtx)
	})}
}

func (a *App) readmeBlocks(blocks []readme.Block) []layout.FlexChild {
	var children []layout.FlexChild
	add := func(gap unit.Dp, w layout.Widget) { children = append(children, readable(gap, w)...) }
	for i, b := range blocks {
		switch {
		case b.Kind == readme.Heading:
			add(20, heading(a.theme, 16, b.Text, colors.bright).Layout)
		case b.Kind == readme.Bullet:
			add(unit.Dp(choose(i > 0 && blocks[i-1].Kind == readme.Bullet, 6, 10)), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(18)
						return label(a.theme, 14, "•", colors.subtle).Layout(gtx)
					}),
					layout.Flexed(1, label(a.theme, 14, b.Text, colors.bright).Layout),
				)
			})
		case len(b.Lines) > 0:
			add(10, func(gtx layout.Context) layout.Dimensions { return a.commandLines(gtx, b.Lines) })
		case len(b.Options) > 0:
			add(10, func(gtx layout.Context) layout.Dimensions { return a.optionTable(gtx, b.Options) })
		case b.Kind == readme.Code:
			add(10, func(gtx layout.Context) layout.Dimensions {
				return codeBox(gtx, 12, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					code := label(a.theme, 12, b.Text, colors.bright)
					code.Font = sharedTheme.T.Mono.Face
					return code.Layout(gtx)
				})
			})
		default:
			add(10, label(a.theme, 14, b.Text, colors.bright).Layout)
		}
	}
	return children
}
