package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

const (
	wereadLoginURL           = "https://weread.qq.com/"
	wereadLoginTabQR         = "qr"
	wereadLoginTabManual     = "manual"
	wereadLoginTabPair       = "pair"
	wereadLoginModalQRWidth  = float32(480)
	wereadLoginModalManWidth = float32(460)
	wereadLoginWebViewHeight = float32(380)
	wereadQRChildWidth       = 520
	wereadQRChildHeight      = 640
	wereadQRCookiePollEvery  = 1500 * time.Millisecond
)

// Seams so tests can drive QR webview availability, cookie reading, and
// lifecycle without instantiating a real WKWebView or touching the network.
var (
	wereadWebViewAvailable = func(w *Window) bool {
		return w != nil && w.window != nil && mygo.WebViewAvailable()
	}
	wereadCreateQRSession = mygo.NewEphemeralSession
	wereadCreateQRWebView = func(w *Window, sess *mygo.Session) (*mygo.WebView, error) {
		return w.window.NewWebView(mygo.WebViewOptions{
			URL: wereadLoginURL,
			Page: mygo.PageOptions{
				Session:   sess,
				UserAgent: core.WereadWebUserAgent,
			},
		})
	}
	wereadCreateQRChildWindow = func(sess *mygo.Session, title string) *mygo.Window {
		return mygo.NewWindow(mygo.WindowOptions{
			Title:  title,
			Width:  wereadQRChildWidth,
			Height: wereadQRChildHeight,
			URL:    wereadLoginURL,
			Page: mygo.PageOptions{
				Session:   sess,
				UserAgent: core.WereadWebUserAgent,
			},
		})
	}
	wereadListQRCookies = func(sess *mygo.Session, targetURL string) ([]mygo.Cookie, error) {
		if sess == nil {
			return nil, nil
		}
		return sess.Cookies.List(mygo.CookieFilter{URL: targetURL})
	}
)

// extractWereadCookieHeader builds a single Cookie header line from the
// session's cookies (including HTTPOnly entries). It reports complete=true
// only when both wr_skey and wr_vid are present and non-empty. Values are
// never logged.
func extractWereadCookieHeader(cookies []mygo.Cookie) (string, bool) {
	if len(cookies) == 0 {
		return "", false
	}
	order := make([]string, 0, len(cookies))
	values := make(map[string]string, len(cookies))
	for _, ck := range cookies {
		name := strings.TrimSpace(ck.Name)
		val := strings.TrimSpace(ck.Value)
		if name == "" || val == "" {
			continue
		}
		if strings.ContainsAny(name, "\r\n;=") || strings.ContainsAny(val, "\r\n;") {
			continue
		}
		if _, seen := values[name]; !seen {
			order = append(order, name)
		}
		values[name] = val
	}
	if values["wr_skey"] == "" || values["wr_vid"] == "" {
		return "", false
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		parts = append(parts, name+"="+values[name])
	}
	return strings.Join(parts, "; "), true
}

func (w *Window) openWereadLogin() {
	w.wereadLoginOpen = true
	w.wereadLoginErr = ""
	w.wereadQRErr = ""
	w.wereadQRLastFailedCookie = ""
	w.wereadCookieFocus = true
	w.stopWereadPair()
	if wereadWebViewAvailable(w) {
		w.wereadLoginTab = wereadLoginTabQR
		w.ensureWereadQRWebView()
	} else {
		w.wereadLoginTab = wereadLoginTabManual
	}
	w.invalidateMainWindow()
}

func (w *Window) closeWereadLogin() {
	w.wereadLoginOpen = false
	w.wereadLoginErr = ""
	w.wereadCookieInput = ""
	w.wereadQRErr = ""
	w.wereadQRLastFailedCookie = ""
	w.stopWereadPair()
	w.destroyWereadQRWebView()
	w.invalidateMainWindow()
}

func (w *Window) resolvedWereadLoginTab() string {
	switch w.wereadLoginTab {
	case wereadLoginTabQR, wereadLoginTabManual, wereadLoginTabPair:
		return w.wereadLoginTab
	}
	if wereadWebViewAvailable(w) {
		return wereadLoginTabQR
	}
	return wereadLoginTabManual
}

func (w *Window) setWereadLoginTab(tab string) {
	if tab != wereadLoginTabQR && tab != wereadLoginTabManual && tab != wereadLoginTabPair {
		return
	}
	if w.wereadLoginTab == tab {
		return
	}
	w.wereadLoginTab = tab
	w.wereadLoginErr = ""
	switch tab {
	case wereadLoginTabManual:
		w.stopWereadPair()
		w.destroyWereadQRWebView()
		w.wereadCookieFocus = true
	case wereadLoginTabPair:
		w.destroyWereadQRWebView()
		w.startWereadPairSession()
	default:
		w.stopWereadPair()
		w.wereadQRErr = ""
		w.wereadQRLastFailedCookie = ""
		w.ensureWereadQRWebView()
	}
	w.invalidateMainWindow()
}

func (w *Window) stopWereadQRPoll() {
	for _, off := range w.wereadQROff {
		if off != nil {
			off()
		}
	}
	w.wereadQROff = nil
	if w.wereadQRStop != nil {
		close(w.wereadQRStop)
		w.wereadQRStop = nil
	}
	w.wereadQRChecking = false
}

func (w *Window) destroyWereadQRWebView() {
	w.stopWereadQRPoll()
	if w.wereadQRWebView != nil {
		v := w.wereadQRWebView
		w.wereadQRWebView = nil
		if !v.IsDestroyed() {
			v.Destroy()
		}
	}
	if w.wereadQRChildWin != nil {
		cw := w.wereadQRChildWin
		w.wereadQRChildWin = nil
		if !cw.IsDestroyed() {
			cw.Close()
		}
	}
	w.wereadQRSession = nil
	w.wereadQRStatus = ""
	w.wereadQRSubmitting = false
}

func (w *Window) ensureWereadQRWebView() {
	if w.wereadQRWebView != nil && !w.wereadQRWebView.IsDestroyed() {
		return
	}
	if w.wereadQRChildWin != nil && !w.wereadQRChildWin.IsDestroyed() {
		return
	}
	if !wereadWebViewAvailable(w) {
		w.wereadQRStatus = "unavailable"
		w.wereadQRErr = ""
		return
	}
	sess := wereadCreateQRSession()
	wv, err := wereadCreateQRWebView(w, sess)
	if err != nil {
		w.wereadQRStatus = "error"
		w.wereadQRErr = err.Error()
		return
	}
	w.wereadQRSession = sess
	w.wereadQRWebView = wv
	w.wereadQRStatus = "waiting"
	w.wereadQRErr = ""
	w.wereadQRLastFailedCookie = ""
	w.attachWereadQRListeners(wv.Page(), sess)
}

func (w *Window) openWereadQRChildWindow(zh bool) {
	w.destroyWereadQRWebView()
	if !mygo.WebViewAvailable() {
		w.wereadQRStatus = "unavailable"
		w.invalidateMainWindow()
		return
	}
	title := "WeRead QR Login"
	if zh {
		title = "微信读书扫码登录"
	}
	sess := wereadCreateQRSession()
	cw := wereadCreateQRChildWindow(sess, title)
	if cw == nil {
		w.wereadQRStatus = "error"
		w.invalidateMainWindow()
		return
	}
	w.wereadQRSession = sess
	w.wereadQRChildWin = cw
	w.wereadQRStatus = "waiting"
	w.wereadQRErr = ""
	w.wereadQRLastFailedCookie = ""
	offClose := cw.OnClosed(func() {
		if w.wereadQRChildWin == cw {
			w.wereadQRChildWin = nil
			w.stopWereadQRPoll()
			w.wereadQRSession = nil
			if w.wereadQRStatus != "success" {
				w.wereadQRStatus = ""
			}
			w.invalidateMainWindow()
		}
	})
	w.attachWereadQRListeners(cw.Page(), sess)
	w.wereadQROff = append(w.wereadQROff, offClose)
	w.invalidateMainWindow()
}

func (w *Window) reloadWereadQRPage() {
	w.wereadQRErr = ""
	w.wereadQRLastFailedCookie = ""
	if w.wereadQRWebView != nil && !w.wereadQRWebView.IsDestroyed() {
		w.wereadQRStatus = "waiting"
		_ = w.wereadQRWebView.Page().LoadURL(wereadLoginURL)
		w.invalidateMainWindow()
		return
	}
	if w.wereadQRChildWin != nil && !w.wereadQRChildWin.IsDestroyed() {
		w.wereadQRStatus = "waiting"
		_ = w.wereadQRChildWin.Page().LoadURL(wereadLoginURL)
		w.invalidateMainWindow()
		return
	}
	w.ensureWereadQRWebView()
	w.invalidateMainWindow()
}

func (w *Window) attachWereadQRListeners(page *mygo.Page, sess *mygo.Session) {
	if page != nil {
		offNav := page.OnDidNavigate(func(string) {
			w.checkWereadQRCookies(sess)
		})
		offFinish := page.OnDidFinishLoad(func() {
			w.checkWereadQRCookies(sess)
		})
		w.wereadQROff = append(w.wereadQROff, offNav, offFinish)
	}
	stop := make(chan struct{})
	w.wereadQRStop = stop
	go func() {
		ticker := time.NewTicker(wereadQRCookiePollEvery)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				mygo.RunOnMain(func() {
					if w.wereadQRStop == stop {
						w.checkWereadQRCookies(sess)
					}
				})
			}
		}
	}()
}

func (w *Window) checkWereadQRCookies(sess *mygo.Session) {
	if sess == nil || w.wereadQRSession != sess || !w.wereadLoginOpen || w.wereadQRChecking || w.wereadQRSubmitting {
		return
	}
	w.wereadQRChecking = true
	wereadSyncStart(func() {
		cookies, err := wereadListQRCookies(sess, wereadLoginURL)
		wereadSyncDeliver(func() {
			w.wereadQRChecking = false
			if w.wereadQRSession != sess || !w.wereadLoginOpen || w.wereadQRSubmitting {
				return
			}
			if err != nil {
				return
			}
			header, ok := extractWereadCookieHeader(cookies)
			if !ok || header == w.wereadQRLastFailedCookie {
				return
			}
			w.submitWereadQRCookie(header)
		})
	})
}

func (w *Window) submitWereadQRCookie(header string) {
	if w.app == nil || w.wereadQRSubmitting || w.app.WereadSyncing {
		return
	}
	w.wereadQRSubmitting = true
	w.wereadQRStatus = "verifying"
	w.wereadQRErr = ""
	w.app.WereadSyncing = true
	w.app.WereadSyncError = ""
	w.app.WereadSyncNotice = ""
	w.invalidateMainWindow()
	wereadSyncStart(func() {
		err := wereadCookieLoginSync(w.app, header)
		wereadSyncDeliver(func() {
			w.app.WereadSyncing = false
			w.wereadQRSubmitting = false
			if err != nil {
				w.wereadQRLastFailedCookie = header
				w.wereadQRStatus = "error"
				w.wereadQRErr = err.Error()
				w.invalidateMainWindow()
				return
			}
			w.wereadQRStatus = "success"
			w.wereadLoginOpen = false
			w.stopWereadPair()
			w.wereadCookieInput = ""
			w.wereadLoginErr = ""
			w.wereadQRErr = ""
			w.wereadQRLastFailedCookie = ""
			w.app.WereadSyncNotice = wereadSyncedNotice(localeIsChinese(frameLocaleForWindow(w)))
			w.destroyWereadQRWebView()
			w.invalidateMainWindow()
		})
	})
}

func (w *Window) wereadLoginModal(c *ui.Context, t mui.Tokens) {
	if !w.wereadLoginOpen || w.app == nil {
		return
	}
	zh := localeIsChinese(c.Locale())
	tab := w.resolvedWereadLoginTab()
	if tab == wereadLoginTabQR && w.wereadQRWebView == nil && w.wereadQRChildWin == nil && w.wereadQRStatus == "" {
		w.ensureWereadQRWebView()
	}

	title := "Connect WeRead"
	if zh {
		title = "连接微信读书"
	}
	modalWidth := wereadLoginModalManWidth
	if tab == wereadLoginTabQR || tab == wereadLoginTabPair {
		modalWidth = wereadLoginModalQRWidth
	}

	open := true
	panel := ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(t.ModalScrim)
		panel.Width(modalWidth).MaxWidth(modalWidth).Shrink(0).
			Padding(mui.Space(4.5), mui.Space(5)).Gap(mui.Space(2.5)).
			Radius(mui.RadiusWindow).Background(t.Surface).Label(title)
		panel.Shadow(0, mui.ElevationModalOffsetY, mui.ElevationModalBlur, mui.ElevationModalSpread, t.ModalShadow)
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Stroke(r, t.Border, mui.RadiusWindow, mui.Hairline)
		})
		panel.Children(func() {
			// Header row: title + close button.
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				mui.SectionHeader.Apply(ui.Text(c, title)).TextColor(t.Text).SingleLine()
				closeLabel := "Close"
				if zh {
					closeLabel = "关闭"
				}
				closeBtn := ui.ButtonBase(c.Key("weread-login-close")).Size(24, 24).Radius(mui.RadiusControl).
					Center().Label(closeLabel).Cursor(ui.CursorPointer).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				closeBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if closeBtn.Hovered() || closeBtn.Pressed() {
						p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
					}
				})
				closeBtn.Children(func() {
					sfsymbols.Symbol(c, "xmark").Size(12).Color(t.Muted).Element.Role(ui.RoleNone)
				})
				if closeBtn.Clicked() {
					w.closeWereadLogin()
				}
			})

			// Segmented switcher between QR login and manual cookie fallback.
			w.wereadLoginTabSwitch(c, t, zh, tab)

			switch tab {
			case wereadLoginTabQR:
				w.wereadQRTabBody(c, t, zh)
			case wereadLoginTabPair:
				w.wereadPairTabBody(c, t, zh)
			default:
				w.wereadManualTabBody(c, t, zh)
			}
		})
	})
	panel.OnShortcut(0, ui.KeyEscape, func() { w.closeWereadLogin() })
	if panel.Dismissed() {
		w.closeWereadLogin()
	}
}

func (w *Window) wereadLoginTabSwitch(c *ui.Context, t mui.Tokens, zh bool, tab string) {
	selected := 0
	switch tab {
	case wereadLoginTabPair:
		selected = 1
	case wereadLoginTabManual:
		selected = 2
	}
	labels := [3]string{"QR sign-in", "Pair phone", "Manual"}
	if zh {
		labels = [3]string{"扫码登录", "传给手机", "手动粘贴"}
	}
	parts := ui.SegmentedBase(c.Key("weread-login-tabs"), &selected, 3)
	track := parts.Track.FillWidth().Height(30).Padding(2).Gap(2).
		Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		AlignItems(ui.Center).Label("Login method")
	track.Children(func() {
		for i, label := range labels {
			seg := parts.Segment(i).Grow(1).Height(24).Radius(4).Center().
				Cursor(ui.CursorPointer).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			if i == selected {
				seg.Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
				seg.Children(func() {
					mui.Secondary.Apply(ui.Text(c, label)).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
				})
			} else {
				seg.Background(t.SurfaceAlt)
				seg.Children(func() {
					mui.Secondary.Apply(ui.Text(c, label)).TextColor(t.Muted).SingleLine()
				})
			}
		}
	})
	if track.Changed() {
		switch selected {
		case 0:
			w.setWereadLoginTab(wereadLoginTabQR)
		case 1:
			w.setWereadLoginTab(wereadLoginTabPair)
		default:
			w.setWereadLoginTab(wereadLoginTabManual)
		}
	}
}

func (w *Window) wereadQRTabBody(c *ui.Context, t mui.Tokens, zh bool) {
	hint := "Scan the QR code in WeChat. After confirmation, folio reads the full session cookie (including HTTPOnly fields) and stores it locally on this Mac only."
	if zh {
		hint = "使用微信扫描下方二维码。确认登录后会自动读取完整 Cookie（含 HTTPOnly 字段），仅保存在这台 Mac 上，不会写入日志或同步。"
	}
	ui.Text(c, hint).FontSize(12).TextColor(t.Muted).Wrap()

	frame := ui.Column(c.Key("weread-qr-frame")).FillWidth().Height(wereadLoginWebViewHeight).
		Radius(mui.RadiusNotice).Background(t.App).Border(mui.Hairline, t.BorderSoft).Clip()
	frame.Children(func() {
		switch {
		case w.wereadQRChildWin != nil && !w.wereadQRChildWin.IsDestroyed():
			msg := "Sign-in window is open. Finish scanning the QR code there."
			if zh {
				msg = "已在独立窗口打开微信读书登录页，请在该窗口完成扫码登录。"
			}
			ui.Column(c).Fill().Center().AlignItems(ui.Center).Gap(mui.Space(2)).Padding(mui.Space(4)).Children(func() {
				sfsymbols.Symbol(c, "macwindow").Size(26).Color(t.Accent).Element.Role(ui.RoleNone)
				ui.Text(c, msg).FontSize(12.5).TextColor(t.Muted).Wrap()
			})
		case w.wereadQRWebView != nil && !w.wereadQRWebView.IsDestroyed():
			ui.WebView(c, w.wereadQRWebView).Fill()
		default:
			msg := "Embedded login view is unavailable. Open the login window or switch to Manual cookie."
			if zh {
				msg = "内嵌扫码视图暂不可用，可点击「独立窗口打开」或切换到「手动粘贴 Cookie」。"
			}
			ui.Column(c).Fill().Center().AlignItems(ui.Center).Gap(mui.Space(2)).Padding(mui.Space(5)).Children(func() {
				sfsymbols.Symbol(c, "qrcode").Size(28).Color(t.Faint).Element.Role(ui.RoleNone)
				ui.Text(c, msg).FontSize(12.5).TextColor(t.Muted).Wrap()
			})
		}
	})

	statusText, statusColor := wereadQRStatusCopy(t, zh, w.wereadQRStatus, w.wereadQRErr)
	if statusText != "" {
		ui.Row(c.Key("weread-qr-status")).FillWidth().Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
			if w.wereadQRStatus == "verifying" || w.wereadQRStatus == "loading" {
				ui.Spinner(c).Size(12, 12).TextColor(t.Accent)
			} else {
				ui.Box(c).Size(7, 7).Radius(4).Background(statusColor)
			}
			ui.Text(c, statusText).FontSize(11.5).TextColor(statusColor).Wrap().Grow(1)
		})
	}

	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(mui.Space(2)).Children(func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			refreshLabel := "Refresh"
			if zh {
				refreshLabel = "刷新页面"
			}
			w.settingsButton(c, t, "weread-qr-refresh", refreshLabel, nil, settingsButtonSecondary, true, "", func() {
				w.reloadWereadQRPage()
			})
			popoutLabel := "Open in window"
			if zh {
				popoutLabel = "独立窗口打开"
			}
			w.settingsButton(c, t, "weread-qr-popout", popoutLabel, nil, settingsButtonSecondary, true, "", func() {
				w.openWereadQRChildWindow(zh)
			})
		})
		cancelLabel := "Cancel"
		if zh {
			cancelLabel = "取消"
		}
		w.settingsButton(c, t, "weread-login-cancel", cancelLabel, nil, settingsButtonSecondary, true, "", func() {
			w.closeWereadLogin()
		})
	})
}

func wereadQRStatusCopy(t mui.Tokens, zh bool, status, errText string) (string, ui.Color) {
	switch status {
	case "verifying":
		if zh {
			return "已捕获 Cookie，正在校验并同步书架…", t.Accent
		}
		return "Cookie captured; verifying and syncing your shelf…", t.Accent
	case "error":
		if errText != "" {
			return errText, t.Danger
		}
		if zh {
			return "登录校验失败，请刷新重试或改用手动粘贴 Cookie。", t.Danger
		}
		return "Login check failed. Refresh to try again or switch to Manual cookie.", t.Danger
	case "unavailable":
		if zh {
			return "当前环境不支持内嵌 WebView，请改用手动粘贴 Cookie。", t.Warning
		}
		return "Embedded WebView is unavailable here. Use Manual cookie instead.", t.Warning
	case "waiting":
		if zh {
			return "等待微信扫码确认…", t.Muted
		}
		return "Waiting for QR scan confirmation…", t.Muted
	default:
		return "", ui.Color{}
	}
}

func (w *Window) wereadManualTabBody(c *ui.Context, t mui.Tokens, zh bool) {
	help := "Open weread.qq.com in a browser, sign in, then copy the Cookie request header (fields such as wr_skey and wr_vid are enough) and paste it below. The cookie stays on this Mac and is never written to logs or synced."
	if zh {
		help = "在浏览器打开 weread.qq.com 并登录，复制请求头里的 Cookie（包含 wr_skey、wr_vid 等字段即可），粘贴到下方。Cookie 只保存在这台 Mac 上，不会写入日志或同步。"
	}
	label := "Web cookie"
	if zh {
		label = "网页版 Cookie"
	}
	submit := "Log in and sync"
	if zh {
		submit = "登录并同步"
	}
	if w.app.WereadSyncing {
		submit = "Syncing…"
		if zh {
			submit = "同步中…"
		}
	}
	ui.Text(c, help).FontSize(12).TextColor(t.Muted).Wrap()
	ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(t.Text).SingleLine()
	field := ui.TextInput(c.Key("weread-cookie-input"), &w.wereadCookieInput).Height(34).
		PaddingX(mui.Space(2)).Radius(mui.RadiusControl).Background(t.SurfaceAlt).
		Border(mui.Hairline, t.Border).TextColor(t.Text).FontSize(12.5).Label(label)
	mui.Control.Apply(field)
	if dx := w.errShakeX(c, "weread-cookie"); dx != 0 {
		field.Translate(dx, 0)
	}
	if w.wereadCookieFocus {
		w.wereadCookieFocus = false
		field.Focus()
	}
	field.OnSubmit(func() { w.startWereadCookieLogin() })
	errText := w.wereadLoginErr
	if errText == "" {
		errText = w.app.WereadSyncError
	}
	if errText != "" {
		ui.Text(c, errText).FontSize(11.5).TextColor(t.Danger).Wrap()
	}
	ui.Row(c).FillWidth().Justify(ui.End).Gap(mui.Space(2)).Padding(mui.Space(1), 0, 0, 0).Children(func() {
		cancelLabel := "Cancel"
		if zh {
			cancelLabel = "取消"
		}
		back := ui.ButtonBase(c.Key("weread-login-cancel")).Height(30).Padding(0, mui.Space(3)).
			Radius(mui.RadiusControl).Label(cancelLabel).Cursor(ui.CursorPointer).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		back.Children(func() {
			mui.Control.Apply(ui.Text(c, cancelLabel)).TextColor(t.Muted).SingleLine()
		})
		if back.Clicked() {
			w.closeWereadLogin()
		}
		login := ui.ButtonBase(c.Key("weread-login-submit")).Height(30).Padding(0, mui.Space(3)).
			Radius(mui.RadiusControl).Background(t.Accent).Label(submit).Cursor(ui.CursorPointer).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		login.Children(func() {
			mui.Control.Apply(ui.Text(c, submit)).TextColor(t.AccentText).SingleLine()
		})
		if login.Clicked() && !w.app.WereadSyncing {
			w.startWereadCookieLogin()
		}
	})
}
