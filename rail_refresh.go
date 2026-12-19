package main

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// railRefreshState holds the refresh work RSS and Read Later run from the rail
// or the Refresh command. Videos keeps its busy flag in App.Busy and WeChat
// Notes in App.WereadSyncing, so one workspace's refresh never shows a spinner
// or disables another workspace's control.
type railRefreshState struct {
	rss       bool
	readLater bool
}

// railRSSRefreshTimeout bounds one manual refresh of every feed so an
// unreachable host cannot leave the rail spinner on forever.
const railRSSRefreshTimeout = 3 * time.Minute

// readLaterRefreshConcurrency caps how many saved pages the rail refresh
// fetches at once, matching the RSS fetcher's own bound.
const readLaterRefreshConcurrency = 4

// railRSSRefreshStart and railRSSRefreshDeliver keep the RSS refresh off the
// frame in the app and inline in tests, like the other background jobs.
var (
	railRSSRefreshStart   = func(job func()) { go job() }
	railRSSRefreshDeliver = mygo.RunOnMain
)

// workspaceRefreshRunning reports whether the named workspace has a refresh in
// flight, including the workspaces that keep their flag on App.
func (w *Window) workspaceRefreshRunning(name string) bool {
	if w == nil || w.app == nil {
		return false
	}
	switch name {
	case WorkspaceVideos:
		return w.app.Busy
	case WorkspaceRSS:
		return w.railRefresh.rss
	case WorkspaceReadLater:
		return w.railRefresh.readLater
	case WorkspaceWeChatNotes:
		return w.app.WereadSyncing
	}
	return false
}

// railRefreshRunningLabel is the control's accessible name while a refresh
// runs: the WeChat Notes page calls its own work Syncing, the rest Refreshing.
func railRefreshRunningLabel(name, locale string) string {
	if name == WorkspaceWeChatNotes {
		if localeIsChinese(locale) {
			return "同步中…"
		}
		return "Syncing…"
	}
	return toolbarCopy(locale).refreshing
}

// refreshWorkspaceDisabledReasonIn reports whether Refresh cannot run for the
// named workspace and the tooltip a reason worth naming shows. The offline
// reason is the same tooltip the board specifies for the library; quota and a
// missing key only block Videos, because they are YouTube API limits.
func (w *Window) refreshWorkspaceDisabledReasonIn(name, locale string) (bool, string) {
	if w.app == nil {
		return true, ""
	}
	switch name {
	case WorkspaceVideos:
		switch {
		case w.offline:
			return true, mui.OfflineTooltipIn(locale)
		case w.app.Busy:
			return true, toolbarCopy(locale).refreshing
		case w.app.refreshBlocked(time.Now()):
			return true, ""
		}
	case WorkspaceRSS:
		switch {
		case w.railRefresh.rss:
			return true, toolbarCopy(locale).refreshing
		case w.offline:
			return true, mui.OfflineTooltipIn(locale)
		}
	case WorkspaceReadLater:
		switch {
		case w.railRefresh.readLater:
			return true, toolbarCopy(locale).refreshing
		case w.offline:
			return true, mui.OfflineTooltipIn(locale)
		}
	case WorkspaceWeChatNotes:
		switch {
		case w.app.WereadSyncing:
			return true, railRefreshRunningLabel(name, locale)
		case w.offline && w.app.WereadLoggedIn:
			return true, mui.OfflineTooltipIn(locale)
		}
	}
	return false, ""
}

// refreshActiveWorkspace refreshes whatever the active workspace shows: videos,
// RSS feeds, saved-page bodies, or WeChat reading notes. The rail button, the
// View menu, its Command-R shortcut and the overflow menu all land here.
func (w *Window) refreshActiveWorkspace() {
	if w.app == nil {
		return
	}
	if disabled, _ := w.refreshDisabledReason(); disabled {
		return
	}
	switch w.activeWorkspaceName() {
	case WorkspaceVideos:
		w.runRefresh(true)
	case WorkspaceRSS:
		w.startRSSWorkspaceRefresh()
	case WorkspaceReadLater:
		w.startReadLaterWorkspaceRefresh()
	case WorkspaceWeChatNotes:
		w.startWereadSavedSync()
	}
}

// startRSSWorkspaceRefresh fetches every feed, reloads the local library and
// publishes the subscription list, while the RSS workspace owns the spinner.
// It never touches App.Busy, so a refresh the reader started from RSS does not
// dim the Videos refresh or the menu bar's library status.
func (w *Window) startRSSWorkspaceRefresh() {
	if w.app == nil || w.app.Store == nil || w.railRefresh.rss {
		return
	}
	w.railRefresh.rss = true
	w.syncRefreshMenu()
	w.invalidateMainWindow()
	railRSSRefreshStart(func() {
		ctx, cancel := context.WithTimeout(context.Background(), railRSSRefreshTimeout)
		defer cancel()
		results, fetchErr := w.app.FetchAllRSSFeeds(ctx, true)
		railRSSRefreshDeliver(func() {
			w.finishRSSWorkspaceRefresh(results, fetchErr)
		})
	})
}

// finishRSSWorkspaceRefresh is the main thread's half of an RSS refresh: it
// reloads what the fetch stored, publishes the subscriptions and reports any
// failure without losing the articles that did arrive.
func (w *Window) finishRSSWorkspaceRefresh(results []core.FetchFeedResult, fetchErr error) {
	w.railRefresh.rss = false
	if fetchErr == nil {
		if err := w.app.ReloadRSS(); err != nil {
			fetchErr = err
		}
	}
	if fetchErr == nil {
		w.app.publishSubscriptionChange()
	}
	failed := 0
	for _, res := range results {
		if res.Error != nil {
			failed++
		}
	}
	w.syncRefreshMenu()
	w.invalidateMainWindow()
	locale := effectiveLocale()
	switch {
	case fetchErr != nil:
		w.toast(nil, rssRefreshFailedCopy(locale, fetchErr), true)
	case failed > 0:
		w.toast(nil, rssRefreshFailedCountCopy(locale, failed), true)
	}
}

func rssRefreshFailedCopy(locale string, err error) string {
	if localeIsChinese(locale) {
		return "刷新订阅源失败：" + err.Error()
	}
	return "Couldn't refresh feeds: " + err.Error()
}

func rssRefreshFailedCountCopy(locale string, failed int) string {
	if localeIsChinese(locale) {
		if failed == 1 {
			return "1 个订阅源刷新失败"
		}
		return fmt.Sprintf("%d 个订阅源刷新失败", failed)
	}
	if failed == 1 {
		return "1 feed failed to refresh"
	}
	return fmt.Sprintf("%d feeds failed to refresh", failed)
}

// startReadLaterWorkspaceRefresh reloads the saved-page list from local storage
// and retries every page whose body has not been fetched or whose last fetch
// failed. The retries run a few at a time and their count drives the rail
// spinner, so a large library cannot start every request at once.
func (w *Window) startReadLaterWorkspaceRefresh() {
	if w.app == nil || w.app.Store == nil || w.railRefresh.readLater {
		return
	}
	if err := w.app.ReloadReadLater(); err != nil {
		w.toast(nil, readLaterRefreshFailedCopy(effectiveLocale(), err), true)
		return
	}
	ids := w.readLaterRetryIDs()
	if len(ids) == 0 {
		w.invalidateMainWindow()
		return
	}
	st := &w.readLater
	st.refreshQueue = append(st.refreshQueue[:0], ids...)
	if st.refreshPending == nil {
		st.refreshPending = make(map[string]bool, len(ids))
	}
	for _, id := range ids {
		delete(st.loaded, id)
		delete(st.failed, id)
	}
	w.railRefresh.readLater = true
	w.syncRefreshMenu()
	w.invalidateMainWindow()
	w.pumpReadLaterRefresh()
}

// readLaterRetryIDs lists the live saved pages without a readable stored body,
// skipping pages whose fetch is already in flight.
func (w *Window) readLaterRetryIDs() []string {
	if w.app == nil || w.app.Store == nil {
		return nil
	}
	ids := make([]string, 0, len(w.app.ReadLaterItems))
	for _, item := range w.app.ReadLaterItems {
		if item.Deleted || w.readLater.fetching[item.ID] {
			continue
		}
		if ex, err := w.app.ReadLaterExtraction(item.ID); err == nil && ex != nil && ex.Succeeded() {
			continue
		}
		ids = append(ids, item.ID)
	}
	return ids
}

// pumpReadLaterRefresh starts waiting retries while the concurrency budget has
// room and ends the rail refresh once the queue and in-flight set are empty.
func (w *Window) pumpReadLaterRefresh() {
	st := &w.readLater
	for len(st.refreshPending) < readLaterRefreshConcurrency && len(st.refreshQueue) > 0 {
		id := st.refreshQueue[0]
		st.refreshQueue = st.refreshQueue[1:]
		if st.fetching[id] {
			continue
		}
		st.refreshPending[id] = true
		w.startReadLaterFetch(id)
	}
	if len(st.refreshQueue) == 0 && len(st.refreshPending) == 0 {
		if w.railRefresh.readLater {
			w.railRefresh.readLater = false
			w.syncRefreshMenu()
			w.invalidateMainWindow()
		}
	}
}

// finishReadLaterRefreshFetch marks one rail refresh retry as settled and
// starts the next waiting page, if any.
func (w *Window) finishReadLaterRefreshFetch(id string) {
	st := &w.readLater
	if st.refreshPending == nil || !st.refreshPending[id] {
		return
	}
	delete(st.refreshPending, id)
	w.pumpReadLaterRefresh()
}

func readLaterRefreshFailedCopy(locale string, err error) string {
	if localeIsChinese(locale) {
		return "重新加载稍后读失败：" + err.Error()
	}
	return "Couldn't reload Read Later: " + err.Error()
}
