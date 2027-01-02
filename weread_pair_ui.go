package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
	"rsc.io/qr"
)

const (
	// wereadPairModalWidth matches the QR login tab so switching tabs does not
	// make the dialog jump.
	wereadPairModalWidth float32 = 480
	wereadPairQRSize     float32 = 176
	wereadPairQRInner    float32 = 150
)

// Seams so tests can drive the clock and skip multicast without touching the
// real network.
var (
	wereadPairStart       = core.StartWereadPair
	wereadPairNow         = time.Now
	wereadPairDisableMDNS = false
)

func (w *Window) wereadPairCookie() string {
	if w.app == nil || w.app.Store == nil {
		return ""
	}
	return strings.TrimSpace(w.app.Store.GetWereadCookie(context.Background()))
}

// startWereadPairSession replaces any running session with a new token, code
// and listener. A signed-out Mac leaves w.wereadPair nil so the panel shows
// the sign-in guidance instead of a dead QR code.
func (w *Window) startWereadPairSession() {
	w.stopWereadPair()
	w.wereadPairErr = ""
	cookie := w.wereadPairCookie()
	if cookie == "" {
		return
	}
	sess, err := wereadPairStart(cookie, core.WereadPairOptions{
		TTL:         core.WereadPairTTL,
		Now:         wereadPairNow,
		DisableMDNS: wereadPairDisableMDNS,
	})
	if err != nil {
		// Core errors carry no cookie material; surface them as-is.
		w.wereadPairErr = err.Error()
		return
	}
	w.wereadPair = sess
	sess.SetOnChange(func() {
		if w.window == nil {
			return
		}
		mygo.RunOnMain(func() {
			if w.wereadPair == sess {
				w.window.Invalidate()
			}
		})
	})
}

func (w *Window) regenerateWereadPair() {
	w.startWereadPairSession()
	w.invalidateMainWindow()
}

// stopWereadPair closes the session immediately, which wipes its token, code
// and cookie and closes the LAN listener. It also drops the cached QR bitmap.
func (w *Window) stopWereadPair() {
	if w.wereadPair != nil {
		old := w.wereadPair
		w.wereadPair = nil
		old.SetOnChange(nil)
		_ = old.Close()
	}
	w.wereadPairQRPayload = ""
	w.wereadPairQR = nil
}

// ensureWereadPairSession starts a session for the pair tab when the Mac is
// signed in and none is running yet (for example right after signing in).
func (w *Window) ensureWereadPairSession() {
	if w.wereadPair != nil || w.wereadPairErr != "" {
		return
	}
	if w.wereadPairCookie() == "" {
		return
	}
	w.startWereadPairSession()
}

func (w *Window) wereadPairTabBody(c *ui.Context, t mui.Tokens, zh bool) {
	// The tab switch runs during build, so the captured tab can already be
	// stale on the click frame; never restart a session we just stopped.
	if w.resolvedWereadLoginTab() != wereadLoginTabPair {
		return
	}
	w.ensureWereadPairSession()
	if w.wereadPairCookie() == "" {
		w.stopWereadPair()
		w.wereadPairErr = ""
		w.wereadPairSignedOutBody(c, t, zh)
		return
	}
	if w.wereadPairErr != "" {
		w.wereadPairErrorBody(c, t, zh)
		return
	}
	sess := w.wereadPair
	if sess == nil {
		w.wereadPairSignedOutBody(c, t, zh)
		return
	}
	remaining := sess.Remaining(wereadPairNow())
	status := sess.Status()
	if status == core.WereadPairWaiting && remaining <= 0 {
		status = core.WereadPairExpired
	}
	if status == core.WereadPairExpired {
		// A clock-driven expiry (tests or a delayed frame) still releases the
		// listener right away instead of waiting for the timer.
		_ = sess.Close()
	}
	switch status {
	case core.WereadPairSuccess:
		w.wereadPairSuccessBody(c, t, zh)
	case core.WereadPairPairing:
		w.wereadPairPairingBody(c, t, zh)
	case core.WereadPairExpired:
		w.wereadPairWaitingBody(c, t, zh, sess, 0, true, false)
	case core.WereadPairRevoked:
		w.wereadPairWaitingBody(c, t, zh, sess, 0, true, true)
	default:
		w.wereadPairWaitingBody(c, t, zh, sess, remaining, false, false)
		// Tick once a second so the countdown and progress track real time.
		c.After(time.Second)
	}
}

func wereadPairFormatCode(code string) string {
	if len(code) == core.WereadPairCodeLength {
		return code[:3] + " " + code[3:]
	}
	return code
}

func wereadPairClock(remaining time.Duration) string {
	secs := int64((remaining + time.Second - 1) / time.Second)
	if secs < 0 {
		secs = 0
	}
	return fmt.Sprintf("%02d:%02d", secs/60, secs%60)
}

// wereadPairQRBitmap encodes the payload into a crisp, quiet-zoned bitmap. It
// is rebuilt only when the payload text changes.
func (w *Window) wereadPairQRBitmap(payload string) *ui.Bitmap {
	if payload == "" {
		return nil
	}
	if w.wereadPairQR != nil && w.wereadPairQRPayload == payload {
		return w.wereadPairQR
	}
	code, err := qr.Encode(payload, qr.M)
	if err != nil {
		return nil
	}
	bmp := ui.NewBitmap(wereadPairQRImage(code, int(wereadPairQRInner))).Pixelated()
	w.wereadPairQRPayload = payload
	w.wereadPairQR = bmp
	return bmp
}

// wereadPairQRImage renders the encoder's module grid at exactly size pixels
// with the standard 4-module quiet zone, so every module stays a crisp square
// regardless of the version the payload selects.
func wereadPairQRImage(code *qr.Code, size int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	total := code.Size + 8
	if code.Size <= 0 || size <= 0 {
		return dst
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{A: 255}
	for y := 0; y < size; y++ {
		my := y*total/size - 4
		for x := 0; x < size; x++ {
			mx := x*total/size - 4
			c := white
			if code.Black(mx, my) {
				c = black
			}
			dst.SetRGBA(x, y, c)
		}
	}
	return dst
}

func pairCopy(zh bool, en, cn string) string {
	if zh {
		return cn
	}
	return en
}

// wereadFixturePlaceholderQR reports whether the current process is a
// parity-evidence fixture launch that draws the design's static demo QR
// instead of a scannable code. The normal product path never sets it.
func wereadFixturePlaceholderQR() bool {
	return strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_NATIVE_QR")) == "1"
}

// wereadDemoQRBits is the 9×9 placeholder pattern in the design prototype.
var wereadDemoQRBits = [81]int{
	1, 1, 1, 0, 1, 0, 1, 1, 1,
	1, 0, 1, 1, 0, 1, 1, 0, 1,
	1, 1, 1, 0, 1, 0, 1, 1, 1,
	0, 1, 0, 1, 1, 0, 0, 1, 0,
	1, 0, 1, 0, 1, 1, 1, 0, 1,
	0, 1, 1, 1, 0, 1, 0, 1, 0,
	1, 1, 1, 0, 1, 1, 1, 0, 1,
	1, 0, 1, 1, 0, 0, 0, 1, 0,
	1, 1, 1, 0, 1, 0, 1, 1, 1,
}

// wereadDemoQRBox paints the prototype's 176 pt white QR tile: 12 pt
// padding, nine 14 pt cells with 3 pt gaps. The pair tab XORs every fifth
// cell, matching the design's second demo pattern.
func wereadDemoQRBox(c *ui.Context, t mui.Tokens, key string, xor bool) ui.Element {
	box := ui.Box(c.Key(key)).Size(176, 176).Shrink(0).Radius(12).
		Background(ui.Hex("#ffffff")).Border(mui.Hairline, t.Border)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		ink := ui.Hex("#1f2023")
		for i, bit := range wereadDemoQRBits {
			on := bit == 1
			if xor && i%5 == 0 {
				on = !on
			}
			if !on {
				continue
			}
			col := i % 9
			row := i / 9
			x := r.X + 13 + float32(col)*17
			y := r.Y + 13 + float32(row)*17
			p.Fill(ui.Rect{X: x, Y: y, W: 14, H: 14}, ink, 1.5)
		}
	})
	return box
}

// wereadPairButton renders the modal's 28 pt action button: secondary buttons
// are outlined on SurfaceAlt, primary ones fill with the accent colour.
func wereadPairButton(c *ui.Context, t mui.Tokens, key, label string, primary bool, onClick func()) {
	var btn ui.Element
	if primary {
		btn = ui.ButtonBase(c.Key(key)).Height(28).Padding(0, mui.Space(3)).
			Radius(mui.RadiusControl).Background(t.Accent).Label(label).Cursor(ui.CursorPointer).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		btn.Children(func() {
			mui.Control.Apply(ui.Text(c, label)).FontWeight(int(mui.Semibold)).TextColor(t.AccentText).SingleLine()
		})
		btn.Draw(func(p *ui.Painter, r ui.Rect) {
			switch {
			case btn.Pressed():
				p.Fill(r, t.Accent.Mix(t.Text, 0.18), mui.RadiusControl)
			case btn.Hovered():
				p.Fill(r, t.Accent.Alpha(0.9), mui.RadiusControl)
			}
		})
	} else {
		btn = ui.ButtonBase(c.Key(key)).Height(28).Padding(0, mui.Space(3)).
			Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
			Label(label).Cursor(ui.CursorPointer).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		btn.Children(func() {
			mui.Control.Apply(ui.Text(c, label)).TextColor(t.Text).SingleLine()
		})
		btn.Draw(func(p *ui.Painter, r ui.Rect) {
			switch {
			case btn.Pressed():
				p.Fill(r, t.Border, mui.RadiusControl)
			case btn.Hovered():
				p.Fill(r, t.BorderSoft, mui.RadiusControl)
			}
		})
	}
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}

func (w *Window) wereadPairStateBox(c *ui.Context, t mui.Tokens, key string, iconBG, iconFG ui.Color, glyph string, spinner bool, title, body string) {
	box := ui.Column(c.Key(key)).FillWidth().Padding(mui.Space(4.5), mui.Space(3.5)).Center().
		AlignItems(ui.Center).Gap(mui.Space(1.5)).Radius(mui.RadiusNotice).
		Background(t.App).Border(mui.Hairline, t.BorderSoft)
	box.Children(func() {
		icon := ui.Box(c).Size(34, 34).Radius(17).Background(iconBG).Center()
		icon.Children(func() {
			if spinner {
				ui.Spinner(c).Size(16, 16).TextColor(iconFG)
			} else {
				ui.Text(c, glyph).FontSize(15).FontWeight(700).TextColor(iconFG)
			}
		})
		ui.Text(c, title).FontSize(13).FontWeight(int(mui.Semibold)).TextColor(t.Text).TextAlign(ui.Center).Wrap()
		ui.Text(c, body).FontSize(11.5).TextColor(t.Muted).TextAlign(ui.Center).MaxWidth(290).Wrap()
	})
}

func (w *Window) wereadPairSignedOutBody(c *ui.Context, t mui.Tokens, zh bool) {
	title := pairCopy(zh, "Sign in on this Mac first", "请先在此 Mac 登录微信读书")
	body := pairCopy(zh,
		"There is no WeRead cookie saved on this Mac yet, so a pairing code cannot be created.",
		"目前本机还没有可用的微信读书 Cookie，无法生成配对码。")
	action := pairCopy(zh, "QR sign-in", "去扫码登录")
	w.wereadPairStateBox(c, t, "weread-pair-signed-out", t.SurfaceAlt, t.Muted, "W", false, title, body)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Children(func() {
		wereadPairButton(c, t, "weread-pair-go-login", action, true, func() {
			if wereadWebViewAvailable(w) {
				w.setWereadLoginTab(wereadLoginTabQR)
			} else {
				w.setWereadLoginTab(wereadLoginTabManual)
			}
		})
	})
}

func (w *Window) wereadPairErrorBody(c *ui.Context, t mui.Tokens, zh bool) {
	title := pairCopy(zh, "Pairing connection failed", "配对连接失败")
	body := pairCopy(zh,
		"The temporary LAN port could not be opened. Check the network and regenerate.",
		"无法开启局域网临时端口，请检查网络后重新生成。")
	if w.wereadPairErr != "" {
		body = w.wereadPairErr
	}
	w.wereadPairStateBox(c, t, "weread-pair-error", t.Danger.Alpha(0.14), t.Danger, "!", false, title, body)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(mui.Space(2)).Children(func() {
		wereadPairButton(c, t, "weread-pair-regen", pairCopy(zh, "Regenerate", "重新生成"), true, func() {
			w.regenerateWereadPair()
		})
		wereadPairButton(c, t, "weread-pair-cancel", pairCopy(zh, "Cancel", "取消"), false, func() {
			w.closeWereadLogin()
		})
	})
}

func (w *Window) wereadPairPairingBody(c *ui.Context, t mui.Tokens, zh bool) {
	title := pairCopy(zh, "Transferring session…", "正在传递登录态…")
	body := pairCopy(zh,
		"Phone connected. Sending encrypted cookie for verification.",
		"已收到手机请求，正在加密下发并等待手机完成校验。")
	w.wereadPairStateBox(c, t, "weread-pair-pairing", t.AccentSoft, t.Accent, "", true, title, body)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Children(func() {
		wereadPairButton(c, t, "weread-pair-cancel", pairCopy(zh, "Cancel", "取消"), false, func() {
			w.closeWereadLogin()
		})
	})
}

func (w *Window) wereadPairSuccessBody(c *ui.Context, t mui.Tokens, zh bool) {
	title := pairCopy(zh, "Sent to phone", "已发送到手机")
	body := pairCopy(zh,
		"This code has been invalidated and the temporary LAN port is closed.",
		"本次配对码已立即销毁，局域网临时端口已关闭。")
	action := pairCopy(zh, "Done", "完成")
	w.wereadPairStateBox(c, t, "weread-pair-success", t.Success.Alpha(0.16), t.Success, "✓", false, title, body)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Children(func() {
		wereadPairButton(c, t, "weread-pair-done", action, true, func() {
			w.closeWereadLogin()
		})
	})
}

// wereadPairWaitingBody draws the waiting, expired and revoked states around
// the same QR card, matching the approved layout.
func (w *Window) wereadPairWaitingBody(c *ui.Context, t mui.Tokens, zh bool, sess *core.WereadPairSession, remaining time.Duration, expired bool, revoked bool) {
	payload := sess.Payload()
	bmp := w.wereadPairQRBitmap(payload)
	address := sess.Address()
	addresses := sess.Addresses()
	code := sess.Code()
	if v := strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_PAIR_CODE")); v != "" {
		code = v
	}
	if v := strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_PAIR_ADDR")); v != "" {
		address = v
	}
	if v := strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_PAIR_TTL_SECS")); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			remaining = time.Duration(secs) * time.Second
		}
	}

	qrRow := ui.Row(c).FillWidth().Justify(ui.Center).Padding(4, 0, 4, 0)
	qrRow.Children(func() {
		if wereadFixturePlaceholderQR() {
			wereadDemoQRBox(c, t, "weread-pair-demo-qr", true)
			return
		}
		// The QR box stays white in both themes so cameras can read it.
		qrBox := ui.Box(c.Key("weread-pair-qr")).Size(wereadPairQRSize, wereadPairQRSize).Shrink(0).
			Radius(12).Background(ui.Hex("#ffffff")).Border(mui.Hairline, t.Border).Padding(mui.Space(3))
		qrBox.Children(func() {
			if expired || revoked {
				line1 := pairCopy(zh, "Expired", "已过期")
				line2 := pairCopy(zh, "Regenerate", "点击重新生成")
				if revoked {
					line1 = pairCopy(zh, "Invalidated", "已失效")
				}
				overlay := ui.ButtonBase(c.Key("weread-pair-qr-regenerate")).Fill().
					Center().Cursor(ui.CursorPointer).Label(line2)
				overlay.Children(func() {
					ui.Column(c).Center().AlignItems(ui.Center).Gap(2).Children(func() {
						ui.Text(c, line1).FontSize(11).FontWeight(int(mui.Semibold)).TextColor(ui.Hex("#1f2023")).TextAlign(ui.Center)
						ui.Text(c, line2).FontSize(11).FontWeight(int(mui.Semibold)).TextColor(ui.Hex("#1f2023")).TextAlign(ui.Center)
					})
				})
				if overlay.Clicked() {
					w.regenerateWereadPair()
				}
			} else if bmp != nil {
				ui.Box(c.Key("weread-pair-qr-image")).Size(wereadPairQRInner, wereadPairQRInner).Shrink(0).Children(func() {
					ui.Image(c, bmp).Fit(ui.Contain).Fill().
						Role(ui.RoleImage).Label(pairCopy(zh, "Pairing QR code", "配对二维码"))
				})
			} else {
				ui.Text(c, pairCopy(zh, "QR unavailable", "二维码不可用")).FontSize(11).
					TextColor(ui.Hex("#1f2023")).TextAlign(ui.Center).Wrap()
			}
		})
	})

	codeText := "— — —"
	codeColor := t.Text
	if expired || revoked {
		codeColor = t.Muted
	} else if code != "" {
		codeText = code
	}
	codeBox := ui.Row(c.Key("weread-pair-code")).FillWidth().Justify(ui.Center).AlignItems(ui.Center).
		Padding(10, 14, 10, 21.28).Radius(10).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft)
	codeBox.Children(func() {
		ui.Text(c, codeText).Font(mui.MonoFont).FontSize(26).FontWeight(int(mui.Semibold)).
			LetterSpacing(7.28).TextColor(codeColor).SingleLine()
	})

	secs := int64((remaining + time.Second - 1) / time.Second)
	if secs < 0 {
		secs = 0
	}
	if expired || revoked {
		secs = 0
	}
	metaRow := ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween)
	metaRow.Children(func() {
		// Multiple LAN interfaces let the reader pick the address the phone
		// can reach; a single interface stays a plain read-only chip.
		if len(addresses) > 1 && strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_PAIR_ADDR")) == "" {
			sel := address
			popup := w.settingsPopup(c, t, "weread-pair-addr", 190, pairAddressChoices(addresses), &sel)
			popup.Label(pairCopy(zh, "Pairing address", "配对地址"))
			if sel != address && sel != "" {
				if sess.SelectAddress(sel) {
					w.wereadPairQRPayload = ""
					w.wereadPairQR = nil
				}
			}
		} else {
			ui.Text(c, address).Font(mui.MonoFont).FontSize(11.5).TextColor(t.Muted).SingleLine()
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "TTL · ").Font(mui.MonoFont).FontSize(11.5).TextColor(t.Muted).SingleLine()
			ui.Text(c, strconv.FormatInt(secs, 10)+"s").Font(mui.MonoFont).FontSize(11.5).
				FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
		})
	})

	note := pairCopy(zh,
		"One-time X25519 encrypted handoff. Expires immediately on claim.",
		"一次性 X25519 加密配对，手机领取后立即失效。")
	ui.Text(c, note).FontSize(11.5).TextColor(t.Muted).TextAlign(ui.Center).Wrap()

	if expired || revoked {
		statusColor := t.Warning
		statusText := pairCopy(zh, "Code expired after 120s. The temporary port has been closed.", "配对码已超过 120 秒有效期，临时端口已自动关闭。")
		if revoked {
			statusText = pairCopy(zh, "This code was invalidated after too many wrong attempts. The temporary port is closed.", "配对码因多次错误尝试已作废，临时端口已关闭。")
		}
		ui.Row(c.Key("weread-pair-status")).FillWidth().Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(4).Background(statusColor)
			ui.Text(c, statusText).FontSize(11.5).TextColor(statusColor).Wrap().Grow(1)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(mui.Space(2)).Children(func() {
			wereadPairButton(c, t, "weread-pair-regen", pairCopy(zh, "Regenerate", "重新生成"), true, func() {
				w.regenerateWereadPair()
			})
			wereadPairButton(c, t, "weread-pair-cancel", pairCopy(zh, "Cancel", "取消"), false, func() {
				w.closeWereadLogin()
			})
		})
	}
}

func pairAddressChoices(addresses []string) []settingsChoice {
	out := make([]settingsChoice, 0, len(addresses))
	for _, addr := range addresses {
		out = append(out, settingsChoice{value: addr, label: addr})
	}
	return out
}
