// Package imgcache provides a memory-bounded, URL-shared image cache for folio.
//
// Unlike mygo/ui/netimage (which keys decoded bitmaps by {url, side} with a
// 128 MB budget and 6 concurrent workers), imgcache keeps one decoded bitmap
// per URL inside a 28 MB memory budget with at most 3 concurrent decodes.
// Requests for a smaller MaxSide reuse the larger decoded bitmap in place,
// and idle off-screen bitmaps can be trimmed on backgrounding or workspace
// switches.
package imgcache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Options say how a picture shows.
type Options struct {
	// Placeholder fills its place until it shows; by default a muted color of
	// the theme.
	Placeholder ui.Color
	// Fit says how it fills what it's given; Cover by default.
	Fit ui.Fit
	// MaxSide bounds the longest side of the bitmap kept, in pixels; by
	// default 2048.
	MaxSide int
	// NoFade shows it at once.
	NoFade bool
}

// Stats reports current in-memory cache usage for tests and diagnostics.
type Stats struct {
	Entries   int
	HeldBytes int64
	Running   int
	QueueLen  int
}

const (
	fadeTime           = 180 * time.Millisecond
	DefaultSide        = 2048
	DefaultMemoryLimit = 28 << 20 // 28 MiB budget (24-32 MiB target)
	DefaultWorkers     = 3        // 2-3 concurrent decodes
	diskLimit          = 256 << 20
	abandoned          = 2 * time.Second
	onScreen           = 2 * time.Second
	maxBytes           = 64 << 20
	maxPixels          = 64 << 20
	tooManyEntries     = 2048
	retryAfter         = 10 * time.Second
	defaultFresh       = 7 * 24 * time.Hour
)

// Image returns an element showing the picture at url: a placeholder, then the
// picture.
func Image(c *ui.Context, url string, o ...Options) ui.Element {
	var opt Options
	if len(o) > 0 {
		opt = o[0]
	}
	src, age, _ := load(c, url, opt.MaxSide)
	fit := opt.Fit
	if fit == 0 {
		fit = ui.Cover
	}
	if src == nil {
		fill := opt.Placeholder
		if fill == (ui.Color{}) {
			fill = c.Theme().Border
		}
		return ui.Box(c).Background(fill).Role(ui.RoleImage)
	}
	e := ui.Image(c, src).Fit(fit).Role(ui.RoleImage)
	if !opt.NoFade && age >= 0 && age < fadeTime {
		e.Opacity(float32(age) / float32(fadeTime))
		c.AnimationFrame()
	}
	return e
}

// Load returns the picture at url, nil while it comes, or err on last failure.
func Load(c *ui.Context, url string, o ...Options) (src ui.ImageSource, err error) {
	maxSide := 0
	if len(o) > 0 {
		maxSide = o[0].MaxSide
	}
	src, _, err = load(c, url, maxSide)
	return src, err
}

// Preload downloads pictures to disk before they show.
func Preload(urls ...string) {
	for _, u := range urls {
		shared.preload(u)
	}
}

// Forget removes a picture from memory and disk.
func Forget(url string) {
	shared.forget(url)
}

// Clear empties memory and disk caches.
func Clear() {
	shared.clear()
}

// SetClient sets the HTTP client used to download pictures.
func SetClient(c *http.Client) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.client = c
}

// TrimIdle evicts cached bitmaps that have not been shown for at least maxAge.
func TrimIdle(maxAge time.Duration) int {
	return shared.trimIdle(maxAge)
}

// ShrinkTo evicts oldest cached bitmaps until held bytes are at or below target.
func ShrinkTo(target int64) {
	shared.shrinkTo(target)
}

// GetStats returns a snapshot of the shared cache's memory and queue state.
func GetStats() Stats {
	return shared.stats()
}

func load(c *ui.Context, url string, maxSide int) (ui.ImageSource, time.Duration, error) {
	if maxSide <= 0 {
		maxSide = DefaultSide
	}
	return shared.request(url, maxSide, c)
}

type entry struct {
	url           string
	src           ui.ImageSource
	size          int64
	side          int // side the current src was decoded for
	requestedSide int // largest side requested for the active or pending decode
	err           error
	used          time.Time
	came          time.Time
	failed        time.Time
	loading       bool
	fresh         bool
	preload       bool
	forgotten     bool
	waiters       []*ui.Context
}

type cache struct {
	mu         sync.Mutex
	entries    map[string]*entry
	queue      []*entry
	running    int
	held       int64
	client     *http.Client
	dir        string
	pruned     bool
	once       sync.Once
	now        func() time.Time
	limit      int64
	maxWorkers int
	decodeFn   func(data []byte, side int) (ui.ImageSource, int64, error)
}

var shared = newCache(DefaultMemoryLimit, DefaultWorkers)

func newCache(limit int64, maxWorkers int) *cache {
	if maxWorkers <= 0 {
		maxWorkers = DefaultWorkers
	}
	return &cache{
		entries:    map[string]*entry{},
		now:        time.Now,
		limit:      limit,
		maxWorkers: maxWorkers,
		decodeFn:   decode,
	}
}

func (m *cache) stats() Stats {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Stats{
		Entries:   len(m.entries),
		HeldBytes: m.held,
		Running:   m.running,
		QueueLen:  len(m.queue),
	}
}

func (m *cache) request(url string, side int, c *ui.Context) (ui.ImageSource, time.Duration, error) {
	m.once.Do(func() {
		mygo.App.OnMemoryWarning(m.dropMemory)
	})
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[url]
	if e == nil {
		e = &entry{url: url, requestedSide: side}
		m.entries[url] = e
	}
	e.used = now
	if side > e.requestedSide {
		e.requestedSide = side
	}
	if e.src != nil {
		age := now.Sub(e.came)
		if e.fresh {
			age = -1
		}
		// Reuse the shared bitmap if it already satisfies or exceeds the requested side.
		if e.side >= side {
			return e.src, age, nil
		}
		// Otherwise keep showing the existing bitmap while upgrading it in place.
		if c != nil && !slices.Contains(e.waiters, c) {
			e.waiters = append(e.waiters, c)
		}
		if !e.loading && (e.err == nil || now.Sub(e.failed) >= retryAfter) {
			e.loading = true
			m.queue = append(m.queue, e)
			m.startLocked()
		}
		return e.src, age, nil
	}
	if c != nil && !slices.Contains(e.waiters, c) {
		e.waiters = append(e.waiters, c)
	}
	if !e.loading && (e.err == nil || now.Sub(e.failed) >= retryAfter) {
		e.loading = true
		m.queue = append(m.queue, e)
		m.startLocked()
	}
	return nil, -1, e.err
}

func (m *cache) preload(url string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries[url] != nil {
		return
	}
	e := &entry{url: url, preload: true, loading: true, used: m.now()}
	m.entries[url] = e
	m.queue = append(m.queue, e)
	m.startLocked()
}

func (m *cache) startLocked() {
	var told []*ui.Context
	for m.running < m.maxWorkers && len(m.queue) > 0 {
		e := m.queue[len(m.queue)-1]
		m.queue = m.queue[:len(m.queue)-1]
		if e.forgotten {
			told = append(told, e.waiters...)
			e.waiters = nil
			continue
		}
		if !e.preload && e.src == nil && m.now().Sub(e.used) > abandoned {
			e.loading = false
			told = append(told, e.waiters...)
			e.waiters = nil
			delete(m.entries, e.url)
			continue
		}
		targetSide := e.requestedSide
		if targetSide <= 0 {
			targetSide = DefaultSide
		}
		m.running++
		go m.bring(e, targetSide)
	}
	if len(m.entries) > tooManyEntries {
		now := m.now()
		for k, e := range m.entries {
			if e.src == nil && !e.loading && now.Sub(e.failed) >= retryAfter {
				told = append(told, e.waiters...)
				delete(m.entries, k)
			}
		}
	}
	if len(told) > 0 {
		go func() {
			for _, c := range told {
				c.Invalidate()
			}
		}()
	}
}

func (m *cache) bring(e *entry, targetSide int) {
	r, err := m.fetch(e.url)
	var src ui.ImageSource
	size := int64(0)
	if err == nil && !e.preload {
		src, size, err = m.safeDecode(r.data, targetSide)
		if err != nil && r.fallback != nil {
			src, size, err = m.safeDecode(r.fallback, targetSide)
			r.store = nil
		} else if err != nil && r.fromDisk {
			if body, meta := m.paths(e.url); body != "" {
				os.Remove(body)
				os.Remove(meta)
			}
		}
	} else if err == nil && r.store != nil && !isPicture(r.data) {
		r.store = nil
	}
	m.mu.Lock()
	gone := e.forgotten
	m.mu.Unlock()
	if err == nil && r.store != nil && !gone {
		r.store()
	}
	m.mu.Lock()
	e.loading = false
	now := m.now()
	switch {
	case gone || e.preload || m.entries[e.url] != e:
		if m.entries[e.url] == e && e.src == nil {
			delete(m.entries, e.url)
		}
	case err != nil:
		e.err, e.failed = err, now
	default:
		// Replace any smaller cached bitmap for this URL in place.
		if e.src != nil && targetSide < e.side {
			// A larger decode already landed; keep it.
		} else {
			m.held -= e.size
			e.src, e.err, e.size, e.side = src, nil, size, targetSide
			e.came, e.fresh = now, r.fromDisk && now.Sub(e.used) < 50*time.Millisecond
			m.held += size
			m.evictLocked(e)
		}
	}
	var waiters []*ui.Context
	if m.entries[e.url] == e && !gone && !e.preload && err == nil && e.requestedSide > e.side {
		// A larger MaxSide was requested while this smaller decode was in flight;
		// re-queue so both UI and non-UI callers receive the upgraded bitmap.
		waiters = slices.Clone(e.waiters)
		e.loading = true
		m.queue = append(m.queue, e)
	} else {
		waiters = e.waiters
		e.waiters = nil
	}
	m.running--
	m.startLocked()
	m.mu.Unlock()
	for _, c := range waiters {
		c.Invalidate()
	}
}

func isPicture(data []byte) bool {
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		return true
	}
	return bytes.Contains(data[:min(len(data), 4096)], []byte("<svg"))
}

func (m *cache) safeDecode(data []byte, side int) (src ui.ImageSource, size int64, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("imgcache: decoding: %v", r)
		}
	}()
	if c, _, cerr := image.DecodeConfig(bytes.NewReader(data)); cerr == nil && int64(c.Width)*int64(c.Height) > maxPixels {
		return nil, 0, fmt.Errorf("imgcache: %d×%d pixels is too many", c.Width, c.Height)
	}
	fn := m.decodeFn
	if fn == nil {
		fn = decode
	}
	return fn(data, side)
}

func decode(data []byte, side int) (ui.ImageSource, int64, error) {
	b, err := ui.DecodeBitmapScaled(data, side)
	if err != nil {
		s, serr := ui.DecodeImage(data)
		if serr != nil {
			return nil, 0, err
		}
		return s, int64(len(data)), nil
	}
	w, h := b.Size()
	return b, int64(w) * int64(h) * 4, nil
}

func (m *cache) evictEntryLocked(e *entry) {
	e.forgotten = true
	m.held -= e.size
	e.size = 0
	delete(m.entries, e.url)
}

func (m *cache) evictLocked(keep *entry) {
	if m.held <= m.limit {
		return
	}
	now := m.now()
	for _, e := range m.heldOldestFirstLocked() {
		if m.held <= m.limit || now.Sub(e.used) < onScreen {
			return
		}
		if e != keep {
			m.evictEntryLocked(e)
		}
	}
}

func (m *cache) trimIdle(maxAge time.Duration) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	removed := 0
	for _, e := range m.heldOldestFirstLocked() {
		if now.Sub(e.used) >= maxAge {
			m.evictEntryLocked(e)
			removed++
		}
	}
	return removed
}

func (m *cache) shrinkTo(target int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if target < 0 {
		target = 0
	}
	for _, e := range m.heldOldestFirstLocked() {
		if m.held <= target {
			return
		}
		m.evictEntryLocked(e)
	}
}

func (m *cache) heldOldestFirstLocked() []*entry {
	var held []*entry
	for _, e := range m.entries {
		if e.src != nil {
			held = append(held, e)
		}
	}
	slices.SortFunc(held, func(a, b *entry) int { return a.used.Compare(b.used) })
	return held
}

func (m *cache) dropMemory() {
	m.mu.Lock()
	defer m.mu.Unlock()
	target := m.held / 4
	for _, e := range m.heldOldestFirstLocked() {
		if m.held <= target {
			return
		}
		m.evictEntryLocked(e)
	}
}

func (m *cache) forget(url string) {
	m.dropLocked(func(u string) bool { return u == url })
	if body, meta := m.paths(url); body != "" {
		os.Remove(body)
		os.Remove(meta)
	}
}

func (m *cache) clear() {
	m.dropLocked(func(string) bool { return true })
	if dir := m.directory(); dir != "" {
		os.RemoveAll(dir)
	}
}

func (m *cache) dropLocked(match func(string) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, e := range m.entries {
		if !match(k) {
			continue
		}
		e.forgotten = true
		m.held -= e.size
		e.size = 0
		delete(m.entries, k)
	}
}

func (m *cache) directory() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		// Share the existing netimage disk cache directory so cached thumbnails
		// stay warm across the transition.
		m.dir = filepath.Join(dir, "mygo-netimage")
	}
	return m.dir
}

func (m *cache) paths(url string) (body, meta string) {
	dir := m.directory()
	if dir == "" {
		return "", ""
	}
	sum := sha256.Sum256([]byte(url))
	name := hex.EncodeToString(sum[:])
	return filepath.Join(dir, name), filepath.Join(dir, name+".json")
}

type metadata struct {
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"lastModified,omitempty"`
	FreshUntil   time.Time `json:"freshUntil"`
}

type fetched struct {
	data     []byte
	fromDisk bool
	store    func()
	fallback []byte
}

func (m *cache) fetch(url string) (fetched, error) {
	body, metaPath := m.paths(url)
	var meta metadata
	var cached []byte
	if body != "" {
		if d, err := os.ReadFile(body); err == nil {
			cached = d
			if raw, err := os.ReadFile(metaPath); err == nil {
				json.Unmarshal(raw, &meta)
			}
			if m.now().Before(meta.FreshUntil) {
				return fetched{data: cached, fromDisk: true}, nil
			}
		}
	}
	stale := fetched{data: cached, fromDisk: true}
	m.mu.Lock()
	client := m.client
	m.mu.Unlock()
	if client == nil {
		client = http.DefaultClient
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return fetched{}, err
	}
	if cached != nil {
		if meta.ETag != "" {
			req.Header.Set("If-None-Match", meta.ETag)
		}
		if meta.LastModified != "" {
			req.Header.Set("If-Modified-Since", meta.LastModified)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		if cached != nil {
			return stale, nil
		}
		return fetched{}, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotModified && cached != nil:
		next := m.metadataOf(res)
		if next.ETag == "" {
			next.ETag = meta.ETag
		}
		if next.LastModified == "" {
			next.LastModified = meta.LastModified
		}
		m.writeMeta(metaPath, next)
		return stale, nil
	case res.StatusCode != http.StatusOK:
		if cached != nil && res.StatusCode >= 500 {
			return stale, nil
		}
		return fetched{}, fmt.Errorf("imgcache: %s: %s", url, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err == nil && len(data) > maxBytes {
		err = fmt.Errorf("imgcache: %s is larger than %d bytes", url, maxBytes)
	}
	if err != nil {
		if cached != nil {
			return stale, nil
		}
		return fetched{}, err
	}
	r := fetched{data: data, fallback: cached}
	if body != "" && !noStore(res) {
		meta := m.metadataOf(res)
		r.store = func() { m.store(body, metaPath, data, meta) }
	}
	return r, nil
}

func noStore(res *http.Response) bool {
	return strings.Contains(strings.ToLower(res.Header.Get("Cache-Control")), "no-store")
}

func (m *cache) metadataOf(res *http.Response) metadata {
	meta := metadata{ETag: res.Header.Get("ETag"), LastModified: res.Header.Get("Last-Modified")}
	now := m.now()
	fresh := defaultFresh
	found := false
	for part := range strings.SplitSeq(strings.ToLower(res.Header.Get("Cache-Control")), ",") {
		part = strings.TrimSpace(part)
		if part == "no-cache" {
			fresh, found = 0, true
			break
		}
		if v, ok := strings.CutPrefix(part, "max-age="); ok {
			if n, err := strconv.Atoi(v); err == nil {
				fresh, found = time.Duration(n)*time.Second, true
			}
		}
	}
	if !found {
		if t, err := http.ParseTime(res.Header.Get("Expires")); err == nil {
			fresh = t.Sub(now)
		}
	}
	meta.FreshUntil = now.Add(fresh)
	return meta
}

func (m *cache) store(body, metaPath string, data []byte, meta metadata) {
	dir := filepath.Dir(body)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "tmp-")
	if err != nil {
		return
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), body)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return
	}
	m.writeMeta(metaPath, meta)
	m.mu.Lock()
	first := !m.pruned
	m.pruned = true
	m.mu.Unlock()
	if first {
		go m.prune(dir, diskLimit)
	}
}

func (m *cache) writeMeta(path string, meta metadata) {
	if raw, err := json.Marshal(meta); err == nil {
		os.WriteFile(path, raw, 0o644)
	}
}

func (m *cache) prune(dir string, limit int64) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type file struct {
		path string
		size int64
		at   time.Time
	}
	var all []file
	var total int64
	for _, f := range files {
		info, err := f.Info()
		if err != nil || strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		if strings.HasPrefix(f.Name(), "tmp-") {
			os.Remove(filepath.Join(dir, f.Name()))
			continue
		}
		all = append(all, file{filepath.Join(dir, f.Name()), info.Size(), info.ModTime()})
		total += info.Size()
	}
	slices.SortFunc(all, func(a, b file) int { return a.at.Compare(b.at) })
	for _, f := range all {
		if total <= limit {
			return
		}
		os.Remove(f.path)
		os.Remove(f.path + ".json")
		total -= f.size
	}
}
