package imgcache

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: 120, G: 160, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", timeout)
}

// Intent: verify imgcache stays within memoryLimit by evicting oldest off-screen
// entries while protecting recently shown on-screen images (YOR-146 phase 2).
func TestCacheBudgetAndOffScreenEviction(t *testing.T) {
	now := time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC)
	c := newCache(1000, 2)
	c.dir = t.TempDir()
	c.now = func() time.Time { return now }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(makeTestPNG(t, 4, 4))
	}))
	defer srv.Close()
	c.client = srv.Client()

	pngBytes := makeTestPNG(t, 10, 10)
	realSrc, err := ui.DecodeBitmapScaled(pngBytes, 10)
	if err != nil {
		t.Fatal(err)
	}
	c.decodeFn = func(data []byte, side int) (ui.ImageSource, int64, error) {
		return realSrc, 400, nil
	}

	// Load first two images (800 bytes <= 1000) with 1.png strictly older.
	c.request(srv.URL+"/1.png", 100, nil)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 && c.stats().HeldBytes == 400 })
	now = now.Add(10 * time.Millisecond)
	c.request(srv.URL+"/2.png", 100, nil)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 && c.stats().HeldBytes == 800 })

	// While 1.png and 2.png are still within the onScreen grace period,
	// loading 3.png must not evict them even though HeldBytes exceeds limit.
	c.request(srv.URL+"/3.png", 100, nil)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 && c.stats().Entries == 3 })
	if got := c.stats().HeldBytes; got != 1200 {
		t.Fatalf("fresh on-screen images should be protected; HeldBytes = %d, want 1200", got)
	}

	// Advance past onScreen grace period so 1.png and 2.png become evictable.
	now = now.Add(onScreen + time.Second)
	c.request(srv.URL+"/4.png", 100, nil)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 && c.stats().HeldBytes <= 1000 })

	st := c.stats()
	if st.HeldBytes != 800 {
		t.Fatalf("HeldBytes = %d, want 800", st.HeldBytes)
	}
	if st.Entries != 2 {
		t.Fatalf("Entries = %d, want 2", st.Entries)
	}
	c.mu.Lock()
	_, has1 := c.entries[srv.URL+"/1.png"]
	_, has4 := c.entries[srv.URL+"/4.png"]
	c.mu.Unlock()
	if has1 {
		t.Fatalf("expected oldest off-screen image 1.png to be evicted")
	}
	if !has4 {
		t.Fatalf("expected newly loaded image 4.png to remain")
	}

	// TrimIdle drops everything older than maxAge.
	now = now.Add(10 * time.Second)
	removed := c.trimIdle(5 * time.Second)
	if removed != 2 {
		t.Fatalf("trimIdle removed %d, want 2", removed)
	}
	if got := c.stats().HeldBytes; got != 0 {
		t.Fatalf("HeldBytes after trimIdle = %d, want 0", got)
	}
}

// Intent: verify one cache entry is shared per URL instead of duplicating by
// {url, side}: smaller requests reuse the larger decode and larger requests
// replace it in place (YOR-146 phase 2).
func TestCacheSharesEntryByURL(t *testing.T) {
	pngBytes := makeTestPNG(t, 20, 20)
	realSrc, err := ui.DecodeBitmapScaled(pngBytes, 20)
	if err != nil {
		t.Fatal(err)
	}
	var decodes atomic.Int32
	c := newCache(DefaultMemoryLimit, 2)
	c.dir = t.TempDir()
	c.decodeFn = func(data []byte, side int) (ui.ImageSource, int64, error) {
		decodes.Add(1)
		return realSrc, int64(side * side), nil
	}
	var fetches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()
	c.client = srv.Client()

	u := srv.URL + "/shared.png"
	// Request large side first.
	c.request(u, 400, nil)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 && c.stats().HeldBytes == 400*400 })

	// Smaller request reuses the shared bitmap without re-decoding or fetching.
	src, _, err := c.request(u, 120, nil)
	if err != nil || src == nil {
		t.Fatalf("expected shared bitmap hit, got src=%v err=%v", src, err)
	}
	if decodes.Load() != 1 || fetches.Load() != 1 {
		t.Fatalf("expected 1 decode and 1 fetch, got decodes=%d fetches=%d", decodes.Load(), fetches.Load())
	}
	if c.stats().Entries != 1 {
		t.Fatalf("Entries = %d, want 1", c.stats().Entries)
	}

	// Larger request replaces the entry in place and updates HeldBytes.
	c.request(u, 600, nil)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 && c.stats().HeldBytes == 600*600 })
	if c.stats().Entries != 1 {
		t.Fatalf("Entries after upgrade = %d, want 1", c.stats().Entries)
	}
}

// Intent: verify concurrent decode/fetch workers never exceed DefaultWorkers
// (3) (YOR-146 phase 2).
func TestCacheWorkerLimit(t *testing.T) {
	pngBytes := makeTestPNG(t, 8, 8)
	realSrc, err := ui.DecodeBitmapScaled(pngBytes, 8)
	if err != nil {
		t.Fatal(err)
	}
	c := newCache(DefaultMemoryLimit, DefaultWorkers)
	c.dir = t.TempDir()
	c.decodeFn = func(data []byte, side int) (ui.ImageSource, int64, error) {
		return realSrc, 256, nil
	}

	var inFlight, peak atomic.Int32
	gate := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			p := peak.Load()
			if cur <= p || peak.CompareAndSwap(p, cur) {
				break
			}
		}
		<-gate
		inFlight.Add(-1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()
	c.client = srv.Client()

	for i := range 8 {
		c.request(srv.URL+"/"+string(rune('a'+i))+".png", 64, nil)
	}
	// Let workers start and saturate.
	time.Sleep(40 * time.Millisecond)
	close(gate)
	waitFor(t, 2*time.Second, func() bool { return c.stats().Running == 0 && c.stats().QueueLen == 0 })

	if got := peak.Load(); got > DefaultWorkers {
		t.Fatalf("peak concurrent workers = %d, exceeds limit %d", got, DefaultWorkers)
	}
	if got := peak.Load(); got == 0 {
		t.Fatalf("expected at least 1 request to run")
	}
}

// Intent: verify evicting an entry while an in-place upgrade decode is in
// flight does not corrupt HeldBytes (YOR-146 phase 2 review finding).
func TestEvictionDuringInFlightUpgradeDoesNotCorruptHeld(t *testing.T) {
	pngBytes := makeTestPNG(t, 10, 10)
	realSrc, err := ui.DecodeBitmapScaled(pngBytes, 10)
	if err != nil {
		t.Fatal(err)
	}
	upgradeStarted := make(chan struct{})
	releaseUpgrade := make(chan struct{})
	var calls atomic.Int32

	c := newCache(DefaultMemoryLimit, 2)
	c.dir = t.TempDir()
	c.decodeFn = func(data []byte, side int) (ui.ImageSource, int64, error) {
		if calls.Add(1) == 2 {
			close(upgradeStarted)
			<-releaseUpgrade
		}
		return realSrc, int64(side), nil
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()
	c.client = srv.Client()

	u := srv.URL + "/u.png"
	c.request(u, 100, nil)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 && c.stats().HeldBytes == 100 })

	// Start in-place upgrade from 100 -> 500 and evict while it is running.
	c.request(u, 500, nil)
	<-upgradeStarted
	c.shrinkTo(0)
	if got := c.stats().HeldBytes; got != 0 {
		t.Fatalf("HeldBytes after shrinkTo(0) = %d, want 0", got)
	}
	close(releaseUpgrade)
	waitFor(t, time.Second, func() bool { return c.stats().Running == 0 })

	st := c.stats()
	if st.HeldBytes != 0 || st.Entries != 0 {
		t.Fatalf("after evicted upgrade completed: HeldBytes=%d Entries=%d, want 0, 0", st.HeldBytes, st.Entries)
	}
}
