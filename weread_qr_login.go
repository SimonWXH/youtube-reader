package main

import (
	"os"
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
	wereadLoginModalWidth    = float32(460)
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
	resetSegThumb(wereadLoginTabsKey)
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
	if os.Getenv("FOLIO_FIXTURE_NATIVE_QR") == "1" {
		return
	}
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
		title = "微信读书登录与配对"
	}
	open := true
	panel := ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(t.ModalScrim)
		panel.Width(wereadLoginModalWidth).MaxWidth(wereadLoginModalWidth).Shrink(0).
			// 17 pt is the prototype sheet-body's 16 px padding plus its 1 px
			// border, so the 426 pt tab track matches the rendered prototype.
			Padding(mui.Space(4.5), 17).Gap(mui.Space(2.5)).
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

const wereadLoginTabsKey = "weread-login-tabs"

func (w *Window) wereadLoginTabSwitch(c *ui.Context, t mui.Tokens, zh bool, tab string) {
	selected := 0
	switch tab {
	case wereadLoginTabManual:
		selected = 1
	case wereadLoginTabPair:
		selected = 2
	}
	labels := [3]string{"QR Scan", "Manual", "LAN Pair"}
	if zh {
		labels = [3]string{"扫码登录", "手动 Cookie", "局域网配对"}
	}
	parts := ui.SegmentedBase(c.Key(wereadLoginTabsKey), &selected, 3)
	track := parts.Track.FillWidth().Height(30).Padding(2).Gap(2).
		Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		AlignItems(ui.Center).Label("Login method")
	segEls := make([]ui.Element, len(labels))
	track.Children(func() {
		for i, label := range labels {
			seg := parts.Segment(i).Grow(1).Height(24).Radius(4).Center().
				Background(ui.Transparent).Transition(mui.Fade).
				Cursor(ui.CursorPointer).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			segEls[i] = seg
			color := t.Muted
			if i == selected {
				color = t.Text
			}
			seg.Children(func() {
				mui.Secondary.Apply(ui.Text(c, label)).FontWeight(int(mui.Medium)).TextColor(color).SingleLine()
			})
		}
	})
	st := segThumbFor(wereadLoginTabsKey)
	reduce := w.effectiveReduceMotion(c)
	track.Draw(func(p *ui.Painter, box ui.Rect) {
		if selected < 0 || selected >= len(segEls) {
			return
		}
		target := segEls[selected].LayoutBounds()
		if target.W <= 0 {
			return
		}
		relX := target.X - box.X
		now := c.Now()
		if !st.init || reduce {
			st.init = true
			st.selIdx = selected
			st.fromX, st.fromW = relX, target.W
			st.toX, st.toW = relX, target.W
			st.curX, st.curW = relX, target.W
			st.start = time.Time{}
		} else if st.selIdx != selected {
			st.fromX, st.fromW = st.curX, st.curW
			st.toX, st.toW = relX, target.W
			st.selIdx = selected
			st.start = now
		} else if st.start.IsZero() {
			st.toX, st.toW = relX, target.W
			st.curX, st.curW = relX, target.W
		}
		if !st.start.IsZero() {
			elapsed := now.Sub(st.start)
			if elapsed >= segThumbDuration {
				st.curX, st.curW = st.toX, st.toW
				st.start = time.Time{}
			} else {
				prog := float32(elapsed) / float32(segThumbDuration)
				st.curX = mui.Lerp(st.fromX, st.toX, mui.EaseProgress(mui.EaseJelly, prog))
				st.curW = mui.Lerp(st.fromW, st.toW, mui.EaseProgress(mui.EaseDrawer, prog))
				c.AnimationFrame()
			}
		}
		thumb := ui.Rect{X: box.X + st.curX, Y: box.Y + 2, W: st.curW, H: box.H - 4}
		p.Fill(thumb, t.Surface, 6)
		p.Stroke(thumb, t.BorderSoft, 6, mui.Hairline)
	})
	if track.Changed() {
		switch selected {
		case 0:
			w.setWereadLoginTab(wereadLoginTabQR)
		case 1:
			w.setWereadLoginTab(wereadLoginTabManual)
		default:
			w.setWereadLoginTab(wereadLoginTabPair)
		}
	}
}

func (w *Window) wereadQRTabBody(c *ui.Context, t mui.Tokens, zh bool) {
	hint := "Scan the QR code with the WeChat Read app. Cookie is stored locally only."
	if zh {
		hint = "请使用微信读书 App 扫描二维码。Cookie 仅存本机。"
	}
	ui.Text(c, hint).FontSize(11.5).TextColor(t.Muted).SingleLine()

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
			if bmp := w.wereadPairQRBitmap(wereadLoginURL); bmp != nil {
				ui.Column(c.Key("weread-qr-native")).Fill().Center().AlignItems(ui.Center).Gap(mui.Space(2.5)).Padding(mui.Space(4)).Children(func() {
					ui.Box(c).Padding(8).Radius(mui.RadiusNotice).Background(ui.RGB(255, 255, 255)).Border(mui.Hairline, t.BorderSoft).Children(func() {
						ui.Image(c, bmp).Size(wereadPairQRInner, wereadPairQRInner)
					})
					note := "Scan to open WeChat Read sign-in, or click Open in window below."
					if zh {
						note = "扫码打开微信读书登录页，或点击下方「独立窗口打开」完成网页登录。"
					}
					ui.Text(c, note).FontSize(11.5).TextColor(t.Muted).Wrap()
				})
				return
			}
			msg := "Embedded login view is unavailable. Open the login window or switch to Manual cookie."
			if zh {
				msg = "内嵌扫码视图暂不可用，可点击「独立窗口打开」或切换到「手动 Cookie」。"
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
		cancelLabel := "Close"
		if zh {
			cancelLabel = "关闭"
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
			return "登录校验失败，请刷新重试或改用手动 Cookie。", t.Danger
		}
		return "Login check failed. Refresh to try again or switch to Manual cookie.", t.Danger
	case "unavailable":
		if zh {
			return "当前环境不支持内嵌 WebView，请改用手动 Cookie。", t.Warning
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
	label := "Paste full Cookie header (must include wr_skey and wr_vid)"
	if zh {
		label = "粘贴完整 Cookie 头（需含 wr_skey 与 wr_vid）"
	}
	submit := "Save Cookie"
	if zh {
		submit = "保存 Cookie"
	}
	if w.app.WereadSyncing {
		submit = "Syncing…"
		if zh {
			submit = "同步中…"
		}
	}
	privacyNote := "Validated by field names only; never written to sync files or logs."
	if zh {
		privacyNote = "保存时只做字段校验，不写入同步文件或日志。"
	}
	ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(t.Text).SingleLine()
	field := ui.TextArea(c.Key("weread-cookie-input"), &w.wereadCookieInput).
		FillWidth().Height(64).Placeholder("wr_vid=••••; wr_skey=••••;").
		Padding(mui.Space(1.5), mui.Space(2)).Radius(mui.RadiusControl).
		Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		TextColor(t.Text).FontSize(12).Label(label)
	if dx := w.errShakeX(c, "weread-cookie"); dx != 0 {
		field.Translate(dx, 0)
	}
	if w.wereadCookieFocus {
		w.wereadCookieFocus = false
		field.Focus()
	}
	ui.Text(c, privacyNote).FontSize(11).TextColor(t.Muted).Wrap()
	errText := w.wereadLoginErr
	if errText == "" {
		errText = w.app.WereadSyncError
	}
	if errText != "" {
		ui.Text(c, errText).FontSize(11.5).TextColor(t.Danger).Wrap()
	}
	ui.Row(c).FillWidth().Justify(ui.End).Gap(mui.Space(2)).Padding(mui.Space(1), 0, 0, 0).Children(func() {
		cancelLabel := "Close"
		if zh {
			cancelLabel = "关闭"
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
