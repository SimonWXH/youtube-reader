package ui

import (
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"strings"
)

// SidebarRowHeight is the height of a navigation row or a group fold row.
// The 2 pt gap between rows comes from each row's 1 pt vertical margin.
const SidebarRowHeight float32 = 32

// SidebarPillRadius is the corner radius of a selected sidebar row's soft
// elevated pill.
const SidebarPillRadius float32 = 9

// SidebarChannelRowHeight is the taller row a channel gets: a 24 pt avatar
// and a 13 pt label need more room than a navigation glyph or a fold chevron.
// Channel rows still keep the 2 pt visual gap from their 1 pt margin.
const SidebarChannelRowHeight float32 = 34

// SidebarChannelAvatar is the channel avatar's diameter in a sidebar row.
const SidebarChannelAvatar float32 = 24

// SidebarFeedIcon is the icon a subscription feed's row carries: a 24 pt
// rounded-square favicon matching the channel avatar size on the same 34 pt row.
const SidebarFeedIcon float32 = 24

// SidebarRenameFieldHeight is the height of the inline rename field in a fold
// row. A 13 pt face lays out an 18 pt line, descenders included, so the field
// keeps a 24 pt content box inside its 1 pt border: the whole glyph box shows,
// vertically centred, with room above and below in the 32 pt fold row.
const SidebarRenameFieldHeight float32 = 26

// ScrollBottomInset is the clear room after the last item of a scrolling
// pane, so the bottom row clears the window's bottom edge at the minimum
// height. The sidebar, grid and detail panes share it.
const ScrollBottomInset float32 = 20

// SidebarRow is one row of the navigation sidebar. A navigation or fold row is
// 32 pt tall; a channel or feed row is 34 pt. Both have a 10 pt (Space(2.5))
// horizontal inset, a 6 pt radius when idle (9 pt SidebarPillRadius when
// selected), and a 2 pt gap to the next row.
//
// A row shows one of four leads: a 16 pt muted glyph (Symbol, Accent when
// selected), a 24 pt channel avatar with a monogram fallback (Channel), a
// 24 pt feed icon in a rounded square (Feed), or a 12 pt disclosure chevron
// that folds the rows below it (Fold). A fold row separates chevron toggle from
// row selection and supports inline renaming. The label is 13 pt Regular, or
// 11 pt Semibold for a fold row, and Count is 11 pt Medium tabular figures at
// the trailing edge.
//
// Hover paints SurfaceAlt. A selected row paints the elevated PillActive
// rounded pill with Text ink and a BorderSoft hairline stroke; it never becomes
// a solid accent fill. MyGo's ButtonBase supplies pointer, Return and Space
// activation, and every row takes the keyboard focus with the shared 2 pt ring
// at the token's 3 pt offset.
//
// A fold row being renamed drops the tint and keeps the sidebar surface: the
// rename field is a control of its own, SidebarRenameFieldHeight tall on the
// row's centre, with the whole 13 pt line box visible inside its border.
type SidebarRow struct {
	Key            string
	Label          string
	Count          string
	CountRoll      bool
	CountDY        float32
	CountOpacity   float32
	Symbol         string // SF Symbol name for the leading navigation glyph
	Channel        bool   // show a channel avatar instead of a glyph
	Feed           bool   // show a subscription feed's rounded-square icon instead of a glyph
	Avatar         string // the channel's or feed's picture URL; empty draws a fallback
	AvatarSeed     string // stable feed ID for the generated geometric icon; empty falls back to Label
	Fold           bool   // this row folds the rows below it
	Grip           bool   // show the six-dot reorder handle before the count
	Expanded       bool   // the fold is open, so the chevron points down
	Selected       bool
	DropHover      bool                 // row is the hovered target of an active channel drag
	DropHoverLabel string               // text inside the callout bubble, e.g. "移入此组" / "Move here"
	Renaming       bool                 // row is currently being renamed inline
	RenameValue    *string              // value buffer for the rename text input
	OnRename       func(newName string) // callback on rename submit
	OnRenameCancel func()               // callback on rename cancel
	OnClick        func()
	OnFoldClick    func()
	OnContextMenu  func(m *ui.Menu)
	OnDoubleClick  func() // callback on double click
	Error          bool   // show warning/failure icon
	ErrorTooltip   string // tooltip detailing failure reason
}

// foldRowSurface is the fill behind a fold row's content. A row being renamed
// hands the surface back to the sidebar: the inline field draws its own
// bordered surface, so the selected tint behind it would read as a second,
// overlapping control.
func (r SidebarRow) foldRowSurface(tokens Tokens) ui.Color {
	if r.DropHover {
		return tokens.AccentSoft
	}
	if r.Renaming {
		return tokens.Sidebar
	}
	if r.Selected {
		return tokens.PillActive
	}
	return tokens.Sidebar
}

// Build creates the row's element in this frame.
func (r SidebarRow) Build(c *ui.Context, tokens Tokens) ui.Element {
	state := Default
	if r.Selected {
		state = Active
	}
	face := tokens.Face(state, false, true)
	rowBg := face.Background
	rowText := face.Text
	rowRadius := RadiusControl
	if r.Selected {
		rowBg = tokens.PillActive
		rowText = tokens.Text
		rowRadius = SidebarPillRadius
	}
	rowHeight := SidebarRowHeight
	if r.Channel || r.Feed {
		rowHeight = SidebarChannelRowHeight
	}
	countColor := tokens.Muted
	if r.Selected {
		countColor = tokens.Text
	}

	if r.Fold {
		container := ui.Row(c).Key(r.Key+":container").
			Height(rowHeight).FillWidth().Gap(0).Padding(0, Space(2.5)).
			Radius(rowRadius).AlignItems(ui.Center).
			Background(r.foldRowSurface(tokens)).TextColor(rowText).
			Transition(Fade).MarginY(1)
		if r.Selected && !r.Renaming && !r.DropHover {
			container.Border(Hairline, tokens.BorderSoft)
		}
		if r.DropHover {
			container.Border(1.5, tokens.Accent)
		}

		glyph := "chevron.right"
		if r.Expanded {
			glyph = "chevron.down"
		}
		chevronColor := tokens.Muted
		if r.DropHover || r.Selected {
			chevronColor = tokens.Accent
		}

		var chevron ui.Element
		var body ui.Element

		container.Children(func() {
			chevron = ui.ButtonBase(c).Key(r.Key + ":fold").
				Width(16).Height(rowHeight).
				Radius(RadiusControl).
				Cursor(ui.CursorPointer).
				Label(toggleLabel(c.Locale(), r.Label)).
				Role(ui.RoleDisclosure).Expanded(r.Expanded)
			chevron.Children(func() {
				sfsymbols.Symbol(c, glyph).Size(12).Color(chevronColor).Element.Role(ui.RoleNone)
			})
			if r.OnFoldClick != nil && chevron.Clicked() {
				r.OnFoldClick()
			}

			if r.Renaming {
				// The field owns its surface and stays at one height, so the
				// 13 pt line keeps its descenders and centres in the row.
				input := ui.TextInput(c.Key(r.Key+":rename-input"), r.RenameValue).
					Height(SidebarRenameFieldHeight).Grow(1).
					Padding(0, Space(2)).Radius(RadiusControl).
					Background(tokens.Surface).Border(Hairline, tokens.Border).
					TextColor(tokens.Text).Label(renameLabel(c.Locale(), r.Label)).
					FocusRingColor(tokens.Focus).FocusRingOffset(FocusRingGap)
				Control.Apply(input).FontSize(13)
				// MyGo paints a focused input's outline with its theme accent,
				// which is not the app's accent: the field's outline is the focus
				// token, the same colour as the ring around it.
				input.DrawOver(func(p *ui.Painter, box ui.Rect) {
					if input.Focused() {
						p.Stroke(box, tokens.Focus, RadiusControl, Hairline)
					}
				})
				input.Focus()
				input.OnShortcut(0, ui.KeyEnter, func() {
					if r.OnRename != nil && r.RenameValue != nil {
						r.OnRename(*r.RenameValue)
					}
				})
				input.OnShortcut(0, ui.KeyEscape, func() {
					if r.OnRenameCancel != nil {
						r.OnRenameCancel()
					}
				})
				input.OnSubmit(func() {
					if r.OnRename != nil && r.RenameValue != nil {
						r.OnRename(*r.RenameValue)
					}
				})
				body = input
			} else {
				btn := ui.ButtonBase(c).Key(r.Key).
					Height(rowHeight).Grow(1).Gap(Space(2)).Padding(0, Space(1)).
					Radius(RadiusControl).TextColor(face.Text).
					Cursor(ui.CursorPointer).Transition(Fade).
					FocusRingColor(tokens.Focus).FocusRingOffset(FocusRingGap).
					Label(r.Label)

				if btn.Focused() || btn.FocusVisible() {
					btn.ZIndex(1)
					container.ZIndex(1)
				}
				if r.OnContextMenu != nil {
					btn.ContextMenu(r.OnContextMenu)
				}
				btn.Children(func() {
					textColor := tokens.Muted
					if r.DropHover {
						textColor = tokens.Accent
					} else if r.Selected {
						textColor = tokens.Text
					}
					SidebarGroupLabel.Apply(ui.Text(c, r.Label)).TextColor(textColor).SingleLine().Grow(1)
					if r.Grip && !r.Renaming && !r.DropHover {
						grip := ui.Row(c.Key(r.Key+":grip")).Width(14).Height(20).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
						grip.Children(func() {
							ui.Icon(c, IconGrip).Size(12, 12).TextColor(tokens.Muted).Opacity(0.28).Role(ui.RoleNone)
						})
					}
					if r.DropHover && r.DropHoverLabel != "" {
						bubble := ui.Row(c).Key(r.Key+":drop-bubble").
							Padding(2, Space(1.5)).Radius(RadiusCheck).
							Background(tokens.AccentSoft).Border(1, tokens.Accent).
							AlignItems(ui.Center)
						bubble.Children(func() {
							Control.Apply(ui.Text(c, r.DropHoverLabel)).FontSize(11).TextColor(tokens.Accent).SingleLine()
						})
					} else if r.Count != "" {
						Metadata.Apply(ui.Text(c, r.Count)).TextColor(countColor).SingleLine()
					}
				})
				if r.OnClick != nil && btn.Clicked() {
					r.OnClick()
				}
				if r.OnDoubleClick != nil && btn.DoubleClicked() {
					r.OnDoubleClick()
				}
				body = btn
			}
		})

		container.Draw(func(p *ui.Painter, box ui.Rect) {
			if r.Renaming || r.DropHover {
				return
			}
			switch {
			case (body.Pressed() || chevron.Pressed()) && !r.Selected:
				p.Fill(box, tokens.Face(Active, false, true).Background, RadiusControl)
			case (container.Hovered() || body.Hovered() || chevron.Hovered()) && !r.Selected:
				p.Fill(box, tokens.Face(Hover, false, true).Background, RadiusControl)
			}
		})

		return body
	}

	if r.Renaming {
		container := ui.Row(c).Key(r.Key+":rename-container").
			Height(rowHeight).FillWidth().Gap(Space(2)).Padding(0, Space(2)).
			Radius(RadiusControl).AlignItems(ui.Center).
			Background(tokens.Sidebar).MarginY(1)
		container.Children(func() {
			switch {
			case r.Channel:
				ChannelAvatar(c, tokens, r.Avatar, r.Label, SidebarChannelAvatar)
			case r.Feed:
				FeedIconSeeded(c, tokens, r.Avatar, r.AvatarSeed, r.Label, SidebarFeedIcon)
			case r.Symbol != "":
				sfsymbols.Symbol(c, r.Symbol).Size(16).Color(tokens.Accent).Element.Role(ui.RoleNone)
			}
			input := ui.TextInput(c.Key(r.Key+":rename-input"), r.RenameValue).
				Height(SidebarRenameFieldHeight).Grow(1).
				Padding(0, Space(2)).Radius(RadiusControl).
				Background(tokens.Surface).Border(Hairline, tokens.Border).
				TextColor(tokens.Text).Label(renameLabel(c.Locale(), r.Label)).
				FocusRingColor(tokens.Focus).FocusRingOffset(FocusRingGap)
			Control.Apply(input).FontSize(13)
			input.DrawOver(func(p *ui.Painter, box ui.Rect) {
				if input.Focused() {
					p.Stroke(box, tokens.Focus, RadiusControl, Hairline)
				}
			})
			input.Focus()
			input.OnShortcut(0, ui.KeyEnter, func() {
				if r.OnRename != nil && r.RenameValue != nil {
					r.OnRename(*r.RenameValue)
				}
			})
			input.OnShortcut(0, ui.KeyEscape, func() {
				if r.OnRenameCancel != nil {
					r.OnRenameCancel()
				}
			})
			input.OnSubmit(func() {
				if r.OnRename != nil && r.RenameValue != nil {
					r.OnRename(*r.RenameValue)
				}
			})
		})
		return container
	}

	el := ui.ButtonBase(c).Key(r.Key).
		Height(rowHeight).FillWidth().Gap(Space(2)).Padding(0, Space(2.5)).
		Radius(rowRadius).Background(rowBg).TextColor(rowText).
		Cursor(ui.CursorPointer).Transition(Fade).MarginY(1).
		FocusRingColor(tokens.Focus).FocusRingOffset(FocusRingGap).
		Label(r.Label)
	if r.Selected {
		el.Border(Hairline, tokens.BorderSoft)
	}
	if el.FocusVisible() {
		el.ZIndex(1)
	}
	if r.OnContextMenu != nil {
		el.ContextMenu(r.OnContextMenu)
	}
	el.Children(func() {
		switch {
		case r.Channel:
			ChannelAvatar(c, tokens, r.Avatar, r.Label, SidebarChannelAvatar)
			Control.Apply(ui.Text(c, r.Label)).FontSize(13).SingleLine().Grow(1)
		case r.Feed:
			FeedIconSeeded(c, tokens, r.Avatar, r.AvatarSeed, r.Label, SidebarFeedIcon)
			Control.Apply(ui.Text(c, r.Label)).FontSize(13).SingleLine().Grow(1)
		case r.Symbol != "":
			symColor := tokens.Muted
			if r.Selected {
				symColor = tokens.Accent
			}
			sfsymbols.Symbol(c, r.Symbol).Size(16).Color(symColor).Element.Role(ui.RoleNone)
			Control.Apply(ui.Text(c, r.Label)).SingleLine().Grow(1)
		default:
			Control.Apply(ui.Text(c, r.Label)).SingleLine().Grow(1)
		}
		if r.Error {
			errIcon := sfsymbols.Symbol(c, "exclamationmark.triangle.fill").Size(12).Color(tokens.Warning).Element.Role(ui.RoleNone)
			if r.ErrorTooltip != "" {
				errIcon.Tooltip(r.ErrorTooltip)
			}
		}
		if r.Count != "" {
			cnt := Metadata.Apply(ui.Text(c, r.Count)).TextColor(countColor).SingleLine()
			if r.CountRoll {
				cnt.Translate(0, r.CountDY).Opacity(r.CountOpacity)
			}
		}
	})
	el.Draw(func(p *ui.Painter, box ui.Rect) {
		switch {
		case r.Selected:
			p.Fill(box, tokens.PillActive, SidebarPillRadius)
			p.Stroke(box, tokens.BorderSoft, SidebarPillRadius, Hairline)
		case el.Pressed():
			p.Fill(box, tokens.Face(Active, false, true).Background, RadiusControl)
		case el.Hovered():
			p.Fill(box, tokens.Face(Hover, false, true).Background, RadiusControl)
		default:
			p.Fill(box, tokens.Sidebar, RadiusControl)
		}
	})
	if r.OnDoubleClick != nil && el.DoubleClicked() {
		r.OnDoubleClick()
	}
	if r.OnClick != nil && el.Clicked() && !r.Renaming {
		r.OnClick()
	}
	return el
}

// toggleLabel and renameLabel name a sidebar group's fold button and rename
// field in the reader's language.
func toggleLabel(locale, label string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "折叠 " + label
	}
	return "Toggle " + label
}

func renameLabel(locale, label string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "重命名 " + label
	}
	return "Rename " + label
}
