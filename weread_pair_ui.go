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
	wereadPairQRSize     float32 = 116
	wereadPairQRInner    float32 = 104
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
	hint := pairCopy(zh,
		"On the same Wi-Fi, scan with folio on Android or enter the 6-digit code. The cookie transfers once and stays local on each device.",
		"在同一 Wi-Fi 下，用 Android 端 folio 扫描二维码或输入配对码。Cookie 仅单次传递并只保存在各自本机。")
	ui.Text(c, hint).FontSize(11.5).TextColor(t.Muted).Wrap()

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
		addresses = []string{v}
	}
	if v := strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_PAIR_TTL_SECS")); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			remaining = time.Duration(secs) * time.Second
		}
	}
	ttl := sess.TTL()
	if ttl <= 0 {
		ttl = core.WereadPairTTL
	}

	frac := float32(0)
	if !expired && ttl > 0 {
		frac = float32(remaining) / float32(ttl)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
	}

	card := ui.Row(c.Key("weread-pair-card")).FillWidth().AlignItems(ui.Center).Gap(mui.Space(3.5)).
		Padding(mui.Space(3)).Radius(mui.RadiusNotice).Background(t.App).Border(mui.Hairline, t.BorderSoft)
	card.Children(func() {
		// The QR box stays white in both themes so cameras can read it.
		qrBox := ui.Box(c.Key("weread-pair-qr")).Size(wereadPairQRSize, wereadPairQRSize).Shrink(0).Center().
			Radius(6).Background(ui.Hex("#ffffff")).Border(mui.Hairline, t.BorderSoft).Padding(mui.Space(1.5))
		qrBox.Children(func() {
			if expired || revoked {
				line1 := pairCopy(zh, "Expired", "已过期")
				line2 := pairCopy(zh, "Regenerate", "点击重新生成")
				if revoked {
					line1 = pairCopy(zh, "Invalidated", "已失效")
				}
				// The overlay itself is the regenerate control, as its copy says.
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

		meta := ui.Column(c.Key("weread-pair-meta")).Grow(1).MinWidth(0).Gap(mui.Space(1.5))
		meta.Children(func() {
			ui.Text(c, pairCopy(zh, "One-time code", "一次性配对码")).FontSize(10.5).TextColor(t.Muted).SingleLine()
			codeText := "— — —"
			codeColor := t.Text
			if expired || revoked {
				// The code is wiped from memory when the session closes, so
				// the expired card shows a placeholder instead of the digits.
				codeColor = t.Muted
			} else if code != "" {
				codeText = wereadPairFormatCode(code)
			}
			ui.Text(c, codeText).Font(mui.MonoFont).FontSize(22).FontWeight(700).
				LetterSpacing(1.2).TextColor(codeColor).SingleLine()

			if len(addresses) > 1 {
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
				chip := ui.Box(c).Padding(mui.Space(0.5), mui.Space(1.5)).Radius(5).
					Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
				chip.Children(func() {
					ui.Text(c, address).Font(mui.MonoFont).FontSize(11).TextColor(t.Muted).SingleLine()
				})
			}

			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, pairCopy(zh, "Expires in", "剩余有效期")).FontSize(11).TextColor(t.Muted).SingleLine()
				clock := "00:00"
				if !expired && !revoked {
					clock = wereadPairClock(remaining)
				}
				ui.Text(c, clock).Font(mui.MonoFont).FontSize(11.5).TextColor(t.Muted).SingleLine()
			})
			ui.Box(c).FillWidth().Height(4).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, t.BorderSoft, 2)
				if frac > 0 {
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, t.Accent, 2)
				}
			})
		})
	})

	statusColor := t.Accent
	statusText := pairCopy(zh, "Waiting for phone… ephemeral port closes right after use.", "等待手机连接… 临时端口已开启，用后即关。")
	switch {
	case revoked:
		statusColor = t.Warning
		statusText = pairCopy(zh, "This code was invalidated after too many wrong attempts. The temporary port is closed.", "配对码因多次错误尝试已作废，临时端口已关闭。")
	case expired:
		statusColor = t.Warning
		statusText = pairCopy(zh, "Code expired after 120s. The temporary port has been closed.", "配对码已超过 120 秒有效期，临时端口已自动关闭。")
	}
	ui.Row(c.Key("weread-pair-status")).FillWidth().Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(7, 7).Radius(4).Background(statusColor)
		ui.Text(c, statusText).FontSize(11.5).TextColor(statusColor).Wrap().Grow(1)
	})

	primary := expired || revoked
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(mui.Space(2)).Children(func() {
		wereadPairButton(c, t, "weread-pair-regen", pairCopy(zh, "Regenerate", "重新生成"), primary, func() {
			w.regenerateWereadPair()
		})
		wereadPairButton(c, t, "weread-pair-cancel", pairCopy(zh, "Cancel", "取消"), false, func() {
			w.closeWereadLogin()
		})
	})
}

func pairAddressChoices(addresses []string) []settingsChoice {
	out := make([]settingsChoice, 0, len(addresses))
	for _, addr := range addresses {
		out = append(out, settingsChoice{value: addr, label: addr})
	}
	return out
}
