package ui

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) previewImage(gtx layout.Context, item model.Application, index int) layout.Dimensions {
	a.loadLocalPreview(item.ID)
	if shot, ok := a.screenshot(item.ID, index); ok {
		bounds := gtx.Constraints.Max
		rect, scale := screenshotPlacement(shot.Size(), bounds)
		if scale == 0 {
			return layout.Dimensions{}
		}
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(layout.FPt(rect.Min))).Push(gtx.Ops).Pop()
		shot.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		return layout.Dimensions{Size: bounds}
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 96) })
}

func screenshotPlacement(source, bounds image.Point) (image.Rectangle, float32) {
	if source.X <= 0 || source.Y <= 0 || bounds.X <= 0 || bounds.Y <= 0 {
		return image.Rectangle{}, 0
	}
	available := image.Pt(max(1, bounds.X-2), max(1, bounds.Y-2))
	scale := min(float32(available.X)/float32(source.X), float32(available.Y)/float32(source.Y))
	// Round the clip outwards so fractional scaling preserves the final row and column.
	size := image.Pt(int(math.Ceil(float64(float32(source.X)*scale))), int(math.Ceil(float64(float32(source.Y)*scale))))
	origin := image.Pt((bounds.X-size.X)/2, (bounds.Y-size.Y)/2)
	return image.Rectangle{Min: origin, Max: origin.Add(size)}, scale
}

func (a *App) galleryThumbButton(id string, index int) *widget.Clickable {
	if a.galleryThumbButtons == nil {
		a.galleryThumbButtons = map[string]*widget.Clickable{}
	}
	key := fmt.Sprintf("%s:%d", id, index)
	click := a.galleryThumbButtons[key]
	if click == nil {
		click = new(widget.Clickable)
		a.galleryThumbButtons[key] = click
	}
	return click
}

func (a *App) appCategoryLabel(item model.Application) string {
	if len(item.Categories) > 0 && item.Categories[0] != "" {
		return item.Categories[0]
	}
	if item.Ecosystem != nil {
		return "Ryoku"
	}
	return "Application"
}

func (a *App) similarApplications(item model.Application) []model.Application {
	if a.catalog == nil {
		return nil
	}
	cat := a.appCategoryLabel(item)
	res := a.catalog.BrowseFor(a.selected, "", cat, a.browseProviders(), false)
	var out []model.Application
	for _, cand := range res.Apps {
		if cand.ID == item.ID || cand.ID == "ryoku:ryostore" || !a.softwareVisible(cand) {
			continue
		}
		out = append(out, cand)
		if len(out) >= 4 {
			break
		}
	}
	return out
}

func (a *App) applicationDetail(gtx layout.Context, item model.Application) layout.Dimensions {
	a.loadMetadata(item)
	display := a.enriched(item)
	variants := item.Variants[a.selected]
	a.updateMethodSelection(gtx, item)
	selected, ok := a.variantSelection[item.ID]
	if !ok || selected < 0 || selected >= len(variants) {
		selected = a.defaultVariant(item)
		a.variantSelection[item.ID] = selected
	}

	if a.backButton.Clicked(gtx) {
		a.selectedID = ""
		a.pending = nil
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}

	catLabel := a.appCategoryLabel(item)
	sourceLabel := "UNAVAILABLE"
	var activeVariant model.Variant
	hasVariant := selected >= 0 && selected < len(variants)
	if hasVariant {
		activeVariant = variants[selected]
		sourceLabel = strings.ToUpper(methodName(activeVariant.Kind))
	} else if item.Ecosystem != nil && !item.Supports(a.selected) {
		sourceLabel = "UPCOMING"
	}

	installed := a.appInstalled(item.ID)
	similar := a.similarApplications(item)
	indices := a.screenshotIndices(item.ID)

	topBar := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return marketButton{theme: a.theme, click: &a.backButton, text: "← Back", Inset: layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}}.Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return statusBadge(gtx, a.theme, strings.ToUpper(catLabel), colors.subtle, colors.surface2)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return statusBadge(gtx, a.theme, sourceLabel, colors.accent, blendColor(colors.surface2, colors.accent, 0.14))
			}),
		)
	}

	heroCard := func(gtx layout.Context) layout.Dimensions {
		return a.staggerReveal(gtx, a.appDetailMotionStart, 0, 0, 14, 280*time.Millisecond, 45*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
			return cutPanel(gtx, colors.surface, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
				dims := layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return cutPanel(gtx, blendColor(colors.surface2, colors.accent, 0.08), colors.line, 8, func(gtx layout.Context) layout.Dimensions {
								side := gtx.Dp(78)
								gtx.Constraints = layout.Exact(image.Pt(side, side))
								return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.applicationIcon(gtx, item, 62)
								})
							})
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(18)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											l := heading(a.theme, unit.Sp(26), display.Name, colors.bright)
											l.MaxLines = 1
											return l.Layout(gtx)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !installed {
												return layout.Dimensions{}
											}
											return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return statusBadge(gtx, a.theme, "Installed", colors.ok, blendColor(colors.surface2, colors.ok, 0.14))
											})
										}),
									)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									dev := display.Developer
									if dev == "" {
										dev = "Independent"
									}
									metaLine := dev
									if hasVariant && activeVariant.Version != "" {
										metaLine += " · v" + activeVariant.Version
									}
									return monoLabel(a.theme, unit.Sp(11), metaLine, colors.subtle).Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if strings.TrimSpace(display.Summary) == "" {
										return layout.Dimensions{}
									}
									l := label(a.theme, unit.Sp(13), display.Summary, colors.cream)
									l.MaxLines = 2
									return l.Layout(gtx)
								}),
							)
						}),
					)
				})
				tickP := float32(1)
				if !a.motionReduced() && !a.appDetailMotionStart.IsZero() {
					elapsed := float32(gtx.Now.Sub(a.appDetailMotionStart)) / float32(340*time.Millisecond)
					if elapsed < 1 {
						tickP = anim.EaseChisel(max(0, elapsed))
						gtx.Execute(op.InvalidateCmd{})
					}
				}
				drawAnimatedCornerTicks(gtx, dims.Size, colors.strong, tickP)
				return dims
			})
		})
	}

	galleryBlock := func(gtx layout.Context) layout.Dimensions {
		if len(indices) == 0 {
			return layout.Dimensions{}
		}
		return a.detailGallery(gtx, item)
	}

	aboutBlock := func(gtx layout.Context) layout.Dimensions {
		return a.staggerReveal(gtx, a.appDetailMotionStart, 2, 0, 14, 280*time.Millisecond, 50*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
			return a.applicationAbout(gtx, display)
		})
	}

	similarBlock := func(colGTX layout.Context) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if len(similar) == 0 {
				return layout.Dimensions{}
			}
			return a.staggerReveal(gtx, a.appDetailMotionStart, 3, 0, 14, 280*time.Millisecond, 50*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
				cols := 2
				if colGTX.Constraints.Max.X < colGTX.Dp(500) {
					cols = 1
				}
				var gridRows []layout.FlexChild
				for start := 0; start < len(similar); start += cols {
					end := min(len(similar), start+cols)
					slice := similar[start:end]
					gridRows = append(gridRows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						var kids []layout.FlexChild
						for c := 0; c < cols; c++ {
							c := c
							kids = append(kids, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if c >= len(slice) {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								right := unit.Dp(10)
								if c == cols-1 {
									right = 0
								}
								return layout.Inset{Right: right, Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.similarAppCard(gtx, slice[c])
								})
							}))
						}
						return layout.Flex{}.Layout(gtx, kids...)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.ruledSectionHead(gtx, "Similar in "+catLabel, kit.Pad2(len(similar)))
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, gridRows...)
					}),
				)
			})
		}
	}

	actionCard := func(gtx layout.Context) layout.Dimensions {
		return cutPanel(gtx, colors.surface, mediaBorder(), 8, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				statusText := "Available"
				statusFg := colors.subtle
				statusBg := colors.surface2
				if installed {
					statusText = "Installed"
					statusFg = colors.ok
					statusBg = blendColor(colors.surface2, colors.ok, 0.14)
				} else if item.Ecosystem != nil && !item.Supports(a.selected) {
					statusText = "Upcoming"
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, monoMediumLabel(a.theme, 11, sourceLabel, colors.accent).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return statusBadge(gtx, a.theme, statusText, statusFg, statusBg)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !hasVariant || activeVariant.Package == "" {
							return layout.Dimensions{}
						}
						pkg := activeVariant.Package
						if activeVariant.Version != "" {
							pkg += " · v" + activeVariant.Version
						}
						return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := monoLabel(a.theme, 11, pkg, colors.dim)
							l.MaxLines = 1
							return l.Layout(gtx)
						})
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if item.Ecosystem != nil && !item.Supports(a.selected) {
							return label(a.theme, unit.Sp(12), "Independent installation is not available yet.", colors.subtle).Layout(gtx)
						}
						return a.actionArea(gtx, item, selected)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.transactionState(gtx, item)
					}),
				)
			})
		})
	}

	specsCard := func(gtx layout.Context) layout.Dimensions {
		dev := display.Developer
		if dev == "" {
			dev = "-"
		}
		host := strings.ToUpper(string(a.selected))
		if host == "" {
			host = "LINUX"
		}
		return cutPanel(gtx, colors.surface, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(14)).Layout(gtx, kit.Facts(sharedTheme, []kit.Fact{
				{Label: "Category", Value: catLabel},
				{Label: "Developer", Value: dev},
				{Label: "Source", Value: sourceLabel, Mono: true},
				{Label: "Host", Value: host, Mono: true},
			}))
		})
	}

	if gtx.Constraints.Max.X >= gtx.Dp(unit.Dp(860)) {
		railW := min(gtx.Dp(350), max(gtx.Dp(290), gtx.Constraints.Max.X*33/100))
		gap := gtx.Dp(20)
		primaryW := max(1, gtx.Constraints.Max.X-railW-gap)
		primaryGTX := gtx
		primaryGTX.Constraints.Max.X = primaryW

		leftRows := []layout.Widget{
			topBar,
			heroCard,
		}
		if len(indices) > 0 {
			leftRows = append(leftRows, galleryBlock)
		}
		if strings.TrimSpace(display.Description) != "" && strings.TrimSpace(display.Description) != strings.TrimSpace(display.Summary) {
			leftRows = append(leftRows, aboutBlock)
		}
		if len(similar) > 0 {
			leftRows = append(leftRows, similarBlock(primaryGTX))
		}

		rightRows := []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.appDetailMotionStart, 1, 18, 0, 280*time.Millisecond, 45*time.Millisecond, actionCard)
			},
			func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.appDetailMotionStart, 2, 18, 0, 280*time.Millisecond, 45*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
					return a.installationPanel(gtx, item, selected)
				})
			},
			func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.appDetailMotionStart, 3, 18, 0, 280*time.Millisecond, 45*time.Millisecond, specsCard)
			},
		}

		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.detailList.Layout(gtx, len(leftRows), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(16)}.Layout(gtx, leftRows[i])
				})
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = railW
				gtx.Constraints.Max.X = railW
				return a.appRailList.Layout(gtx, len(rightRows), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, rightRows[i])
				})
			}),
		)
	}

	// Narrow stacked layout
	rows := []layout.Widget{
		topBar,
		heroCard,
		actionCard,
	}
	if len(indices) > 0 {
		rows = append(rows, galleryBlock)
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return a.installationPanel(gtx, item, selected)
	})
	if strings.TrimSpace(display.Description) != "" && strings.TrimSpace(display.Description) != strings.TrimSpace(display.Summary) {
		rows = append(rows, aboutBlock)
	}
	if len(similar) > 0 {
		rows = append(rows, similarBlock(gtx))
	}
	return a.detailList.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, rows[i])
	})
}

func (a *App) similarAppCard(gtx layout.Context, item model.Application) layout.Dimensions {
	a.loadIcon(item)
	click := a.cardClick(item)
	if click.Clicked(gtx) {
		a.openDetail(item)
		gtx.Execute(op.InvalidateCmd{})
	}
	hp := a.hoverProgress(gtx, "sim:"+item.ID, click.Hovered() || gtx.Focused(click))
	bg := blendColor(colors.surface, colors.surface2, 0.35+0.45*float64(hp))
	border := blendColor(colors.line, colors.accent, float64(hp))
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.hoverLift(gtx, "sim:"+item.ID, click, func(gtx layout.Context) layout.Dimensions {
			return cutPanel(gtx, bg, border, 6, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 40) }),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := mediumLabel(a.theme, unit.Sp(14), item.Name, colors.bright)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := label(a.theme, unit.Sp(11), item.Summary, colors.subtle)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
							)
						}),
					)
				})
			})
		})
	})
}

func (a *App) detailGallery(gtx layout.Context, item model.Application) layout.Dimensions {
	indices := a.screenshotIndices(item.ID)
	count := len(indices)
	if count == 0 {
		return layout.Dimensions{}
	}
	a.galleryIndex = min(a.galleryIndex, count-1)
	if count > 1 {
		if a.galleryPrevious.Clicked(gtx) {
			a.setGalleryIndex(a.galleryIndex-1, count, gtx.Now)
		}
		if a.galleryNext.Clicked(gtx) {
			a.setGalleryIndex(a.galleryIndex+1, count, gtx.Now)
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims, _ := a.apertureReveal(gtx, a.appDetailMotionStart, func(gtx layout.Context) layout.Dimensions {
				height := unit.Dp(min(400, float32(gtx.Constraints.Max.X)/max(gtx.Metric.PxPerDp, 1)*0.58))
				size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
				if size.X <= 0 || size.Y <= 0 {
					return layout.Dimensions{}
				}
				gtx.Constraints = layout.Exact(size)
				return mediaSurface(gtx, colors.surface2, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
					fromIdx := min(a.galleryFrom, count-1)
					a.gallerySlide(gtx,
						func(gtx layout.Context) layout.Dimensions { return a.previewImage(gtx, item, indices[fromIdx]) },
						func(gtx layout.Context) layout.Dimensions { return a.previewImage(gtx, item, indices[a.galleryIndex]) },
					)
					if count > 1 {
						side := gtx.Dp(34)
						for i, click := range []*widget.Clickable{&a.galleryPrevious, &a.galleryNext} {
							x := gtx.Dp(10)
							iconID, name := "collapse", "Previous screenshot"
							if i == 1 {
								x = size.X - side - gtx.Dp(10)
								iconID, name = "expand", "Next screenshot"
							}
							off := op.Offset(image.Pt(x, (size.Y-side)/2)).Push(gtx.Ops)
							ctx := gtx
							ctx.Constraints = layout.Exact(image.Pt(side, side))
							click.Layout(ctx, func(gtx layout.Context) layout.Dimensions {
								semantic.LabelOp(name).Add(gtx.Ops)
								bg := withAlpha(colors.bg, 150)
								fg := colors.bright
								if click.Hovered() || gtx.Focused(click) {
									bg = withAlpha(colors.bg, 220)
									fg = colors.accent
								}
								kit.Fill(gtx, sharedTheme, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(6), bg)
								return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
									return navigationIcons[iconID].Layout(gtx, fg)
								})
							})
							off.Pop()
						}
					}
					drawCornerTicks(gtx, size, colors.strong)
					return layout.Dimensions{Size: size}
				})
			})
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if count < 2 {
				return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, monoLabel(a.theme, 10, fmt.Sprintf("FIG. 01 / 01 · %s", strings.ToUpper(item.Name)), colors.dim).Layout)
			}
			var thumbs []layout.FlexChild
			for i := 0; i < count; i++ {
				i := i
				thumbs = append(thumbs, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					click := a.galleryThumbButton(item.ID, i)
					if click.Clicked(gtx) {
						a.setGalleryIndex(i, count, gtx.Now)
					}
					active := i == a.galleryIndex
					border := colors.line
					if active {
						border = colors.accent
					} else if click.Hovered() || gtx.Focused(click) {
						border = colors.strong
					}
					return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							thumbSize := image.Pt(gtx.Dp(88), gtx.Dp(52))
							gtx.Constraints = layout.Exact(thumbSize)
							return mediaSurface(gtx, colors.surface2, border, func(gtx layout.Context) layout.Dimensions {
								return a.previewImage(gtx, item, indices[i])
							})
						})
					})
				}))
			}
			thumbs = append(thumbs,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
				layout.Rigid(monoLabel(a.theme, 10, fmt.Sprintf("FIG. %s", kit.Ordinal(a.galleryIndex+1, count)), colors.dim).Layout),
			)
			return layout.Inset{Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, thumbs...)
			})
		}),
	)
}

func (a *App) applicationAbout(gtx layout.Context, item model.Application) layout.Dimensions {
	description := strings.TrimSpace(item.Description)
	if description == "" || description == strings.TrimSpace(item.Summary) {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "About", "OVERVIEW")
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return cutPanel(gtx, colors.surface, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(14)).Layout(gtx, label(a.theme, unit.Sp(13), description, colors.cream).Layout)
			})
		}),
	)
}

func (a *App) installationPanel(gtx layout.Context, item model.Application, selected int) layout.Dimensions {
	if item.Ecosystem != nil && !item.Supports(a.selected) {
		return layout.Dimensions{}
	}
	variants := item.Variants[a.selected]
	visibleCount := 0
	for i := range variants {
		if a.providerEnabled(variants[i].Kind) || a.service.VariantInstalled(item.ID, i) {
			visibleCount++
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "Sources", kit.Pad2(visibleCount))
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
	}
	for i := range variants {
		if !a.providerEnabled(variants[i].Kind) && !a.service.VariantInstalled(item.ID, i) {
			continue
		}
		i := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.methodOption(gtx, item, i, i == selected) }))
	}
	if len(variants) == 0 {
		children = append(children, layout.Rigid(label(a.theme, unit.Sp(13), "No compatible installation method is available.", colors.subtle).Layout))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if selected < 0 || selected >= len(variants) {
			return layout.Dimensions{}
		}
		variant := variants[selected]
		if variant.Kind == model.ProviderNixConfig && a.showConfig {
			return a.nixConfigGuide(gtx, variant)
		}
		text := strings.TrimSpace(preferredFallbackText(a.state.Data.PreferredProvider, variant.Kind) + "\n" + variant.Notes)
		if variant.Version != "" {
			text = strings.TrimSpace(text + "\nVersion " + variant.Version)
		}
		if text == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, label(a.theme, unit.Sp(12), text, colors.subtle).Layout)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (a *App) transactionState(gtx layout.Context, item model.Application) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.pending == nil || a.pending.AppID != item.ID {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.planPanel(gtx, *a.pending) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.transactionApp != item.ID {
				return layout.Dimensions{}
			}
			text := a.status
			if a.busy {
				text = "Working on this application…"
			}
			return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, label(a.theme, unit.Sp(12), text, chooseColor(a.statusBad, colors.bad, colors.subtle)).Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.failedPlan == nil || a.failedPlan.AppID != item.ID {
				return layout.Dimensions{}
			}
			if a.retryButton.Clicked(gtx) {
				plan := *a.failedPlan
				a.pending = &plan
			}
			return layout.Inset{Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(button(a.theme, &a.retryButton, "Try again", false).Layout),
					layout.Rigid(material.CheckBox(a.theme, &a.transactionLogs, "Technical details").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !a.transactionLogs.Value {
							return layout.Dimensions{}
						}
						l := label(a.theme, unit.Sp(12), a.transactionOutput, colors.subtle)
						l.MaxLines = 10
						return l.Layout(gtx)
					}),
				)
			})
		}),
	)
}
