package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simon/youtube-reader/core"
)

// errWereadCookieMissing is shown when the reader presses sync before pasting
// a web cookie. No network request is made in that state.
var errWereadCookieMissing = errors.New("no weread cookie saved")

const wereadCookieExpiredText = "cookie is invalid or expired; sign in to WeRead on the web again and paste a fresh cookie"

// Seams the UI calls so tests can drive login and sync without the network.
var (
	wereadCookieLoginSync = func(a *App, raw string) error { return a.syncWereadWithCookie(raw) }
	wereadSavedCookieSync = func(a *App) error { return a.syncWereadSaved() }
	wereadSavedBookSync   = func(a *App, bookID string) error { return a.syncWereadSavedBook(bookID) }
	wereadPopularLoad     = func(a *App, bookID string) error { return a.loadWereadPopular(bookID) }
)

func sanitizeWereadCookie(raw string) (string, error) {
	cookie := strings.TrimSpace(raw)
	if cookie == "" {
		return "", errors.New("cookie is empty")
	}
	if strings.ContainsAny(cookie, "\r\n") {
		return "", errors.New("cookie must be a single line")
	}
	// A copied browser header sometimes keeps the "Cookie:" prefix.
	if len(cookie) > 7 && strings.EqualFold(cookie[:7], "cookie:") {
		cookie = strings.TrimSpace(cookie[7:])
	}
	if cookie == "" || !strings.Contains(cookie, "=") {
		return "", errors.New("cookie should look like name=value; name2=value2")
	}
	return cookie, nil
}

// syncWereadWithCookie verifies a pasted web cookie by syncing with it, then
// saves the final cookie (including any server rotation) locally only after
// the pass succeeds so a bad value is never persisted.
func (a *App) syncWereadWithCookie(raw string) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	cookie, err := sanitizeWereadCookie(raw)
	if err != nil {
		return err
	}
	ctx := context.Background()
	out, err := core.SyncWereadWeb(ctx, a.Store, cookie, "", 0)
	if err != nil {
		if errors.Is(err, core.ErrWereadCookieExpired) {
			return errors.New(wereadCookieExpiredText)
		}
		return err
	}
	finalCookie := strings.TrimSpace(out.Cookie)
	if finalCookie == "" {
		finalCookie = cookie
	}
	if err := a.Store.SetWereadCookie(ctx, finalCookie); err != nil {
		return err
	}
	a.WereadSyncBlocked = false
	return a.ReloadWeread()
}

// syncWereadSaved syncs with the locally saved web cookie. A confirmed expiry
// prompts a fresh sign-in but leaves the stored cookie in place; only an
// explicit sign-out clears it.
func (a *App) syncWereadSaved() error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	ctx := context.Background()
	cookie := strings.TrimSpace(a.Store.GetWereadCookie(ctx))
	if cookie == "" {
		return errWereadCookieMissing
	}
	out, err := core.SyncWereadWeb(ctx, a.Store, cookie, "", 0)
	if err != nil {
		if errors.Is(err, core.ErrWereadCookieExpired) {
			_ = a.ReloadWeread()
			return errors.New(wereadCookieExpiredText)
		}
		return err
	}
	if final := strings.TrimSpace(out.Cookie); final != "" && final != cookie {
		if err := a.Store.SetWereadCookie(ctx, final); err != nil {
			return err
		}
	}
	a.WereadSyncBlocked = false
	return a.ReloadWeread()
}

// syncWereadSavedBook refreshes the selected book's notes and reading stats
// with the saved cookie without walking the whole recent-books list.
func (a *App) syncWereadSavedBook(bookID string) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	bookID = strings.TrimSpace(bookID)
	if bookID == "" {
		return a.syncWereadSaved()
	}
	ctx := context.Background()
	cookie := strings.TrimSpace(a.Store.GetWereadCookie(ctx))
	if cookie == "" {
		return errWereadCookieMissing
	}
	out, err := core.SyncWereadWeb(ctx, a.Store, cookie, bookID, 0)
	if err != nil {
		_ = a.ReloadWeread()
		if errors.Is(err, core.ErrWereadCookieExpired) {
			return errors.New(wereadCookieExpiredText)
		}
		return err
	}
	if final := strings.TrimSpace(out.Cookie); final != "" && final != cookie {
		if err := a.Store.SetWereadCookie(ctx, final); err != nil {
			return err
		}
	}
	a.WereadSyncBlocked = false
	return a.ReloadWeread()
}

// signOutWeread clears the saved cookie but keeps the synced books and notes
// readable offline.
func (a *App) signOutWeread() error {
	if a.Store == nil {
		return nil
	}
	if err := a.Store.ClearWereadCookie(context.Background()); err != nil {
		return err
	}
	a.WereadSyncError = ""
	a.WereadSyncNotice = ""
	return a.ReloadWeread()
}

// loadWereadPopular fetches one book's popular highlights with the saved
// cookie and refreshes the in-memory list when the book is still selected.
func (a *App) loadWereadPopular(bookID string) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	ctx := context.Background()
	cookie := strings.TrimSpace(a.Store.GetWereadCookie(ctx))
	if cookie == "" {
		return errWereadCookieMissing
	}
	items, err := core.FetchWereadPopularHighlights(ctx, a.Store, cookie, bookID, 0)
	if err != nil {
		if errors.Is(err, core.ErrWereadCookieExpired) {
			return errors.New(wereadCookieExpiredText)
		}
		return err
	}
	if a.WereadSelectedBookID == bookID {
		a.WereadPopularHighlights = items
	}
	return nil
}

func wereadFormatDuration(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	minutes := seconds / 60
	if minutes == 0 && seconds > 0 {
		minutes = 1
	}
	hours := minutes / 60
	mins := minutes % 60
	if hours > 0 && mins > 0 {
		return fmt.Sprintf("%d小时%d分钟", hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小时", hours)
	}
	return fmt.Sprintf("%d分钟", mins)
}

func wereadFormatDurationShort(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	minutes := seconds / 60
	if minutes == 0 && seconds > 0 {
		minutes = 1
	}
	hours := minutes / 60
	mins := minutes % 60
	if hours > 0 && mins > 0 {
		return fmt.Sprintf("%d小时%d分", hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小时", hours)
	}
	return fmt.Sprintf("%d分", mins)
}

func wereadDayFromTime(t time.Time) int {
	return t.Year()*10000 + int(t.Month())*100 + t.Day()
}

func wereadTodayDay() int {
	return wereadDayFromTime(time.Now())
}

func wereadDayFromTimestamp(createTime int64) int {
	if createTime <= 0 {
		return 0
	}
	var t time.Time
	if createTime > 1e12 {
		t = time.UnixMilli(createTime)
	} else if createTime > 1e9 {
		t = time.Unix(createTime, 0)
	} else {
		return 0
	}
	return wereadDayFromTime(t)
}
