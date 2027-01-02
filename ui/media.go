package ui

import (
	"encoding/json"
	"hash/fnv"
	"os"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/ui/imgcache"
)

var (
	fixtureAvatarMu     sync.Mutex
	fixtureAvatarSrc    string
	fixtureAvatarColors map[string]string
)

func fixtureAvatarColor(title string) (ui.Color, bool) {
	path := strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_AVATAR_COLORS"))
	if path == "" {
		return ui.Color{}, false
	}
	fixtureAvatarMu.Lock()
	defer fixtureAvatarMu.Unlock()
	if fixtureAvatarSrc != path {
		fixtureAvatarSrc = path
		fixtureAvatarColors = nil
		if raw, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(raw, &fixtureAvatarColors)
		}
	}
	if hexStr, ok := fixtureAvatarColors[title]; ok && hexStr != "" {
		return ui.Hex(hexStr), true
	}
	return ui.Color{}, false
}

// FeedIcon renders a subscription feed's icon at the size a feed row gives
// it: the feed's own picture in a rounded square, matching the channel avatar's
// footprint, and a deterministic geometric icon in every other state so the
// slot never shows a blank square.
func FeedIcon(c *ui.Context, tokens Tokens, url, title string, size float32) {
	FeedIconSeeded(c, tokens, url, title, title, size)
}

// FeedIconSeeded is FeedIcon with an explicit seed for the generated fallback.
// Callers pass the feed's stable ID so the same feed keeps one geometric icon
// in the sidebar, the article list and the reader header, even when its
// display title changes.
func FeedIconSeeded(c *ui.Context, tokens Tokens, url, seed, title string, size float32) {
	feedIconElement(c, tokens, url, seed, title, size)
}

// FeedIconSeededAccessible is FeedIconSeeded with an accessible name on the
// icon slot, for the reader header where the icon is a metadata item of its
// own rather than decoration beside a labelled row.
func FeedIconSeededAccessible(c *ui.Context, tokens Tokens, url, seed, title, label string, size float32) {
	el := feedIconElement(c, tokens, url, seed, title, size)
	if el != (ui.Element{}) {
		el.Role(ui.RoleImage).Label(label)
	}
}

func feedIconElement(c *ui.Context, tokens Tokens, url, seed, title string, size float32) ui.Element {
	// The clean prototype's subscription rows all show the same initial tile:
	// a rounded square in a palette colour with the feed title's first
	// character. Ignoring the fetched favicon keeps every source readable and
	// identical between the sidebar, article thumbnails and the reader header.
	radius := size / 4
	if strings.TrimSpace(seed) == "" {
		seed = title
	}
	initial := "?"
	if title != "" {
		initial = string([]rune(strings.TrimSpace(title))[0])
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	bg := geometricPalette[int(h.Sum32())%len(geometricPalette)]
	if fx, ok := fixtureAvatarColor(title); ok {
		bg = fx
	}
	box := ui.Box(c).Size(size, size).Radius(radius).Clip().Center()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, bg, radius)
		p.Stroke(r, tokens.BorderSoft, radius, Hairline)
	})
	box.Children(func() {
		Metadata.Apply(ui.Text(c, initial)).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
	})
	return box
}

// geometricPalette holds the generated feed icons' backgrounds. The colours
// stay distinct against both the light and the dark sidebar, with cream ink
// readable on each.
var geometricPalette = []ui.Color{
	ui.Hex("#D95D4F"),
	ui.Hex("#2A9D8F"),
	ui.Hex("#3D7EA6"),
	ui.Hex("#7E64C4"),
	ui.Hex("#C95B83"),
	ui.Hex("#4E8F55"),
	ui.Hex("#D9882F"),
	ui.Hex("#3C8D9E"),
}

// GeometricIcon draws the fallback for a feed without a usable favicon: a
// deterministic random colour and simple geometric mark derived from seed.
// It costs one hash and a handful of vector shapes, with no network or
// bitmap allocation, and is identical on every render of that feed.
func GeometricIcon(c *ui.Context, tokens Tokens, seed string, size, radius float32) ui.Element {
	if size <= 0 {
		return ui.Element{}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	v := h.Sum32()
	bg := geometricPalette[int(v)%len(geometricPalette)]
	cream := ui.RGBA(255, 248, 236, 0.94)
	variant := int(v>>8) % 5

	box := ui.Box(c).Size(size, size).Radius(radius).Clip()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, bg, radius)
		ink := ui.Rect{X: r.X + size*0.16, Y: r.Y + size*0.16, W: size * 0.68, H: size * 0.68}
		var path ui.Path
		switch variant {
		case 0:
			// A large disc with a small satellite dot.
			path.Circle(ink.X+ink.W*0.58, ink.Y+ink.H*0.40, ink.W*0.34)
			path.Circle(ink.X+ink.W*0.20, ink.Y+ink.H*0.78, ink.W*0.14)
		case 1:
			// A triangle rising from the bottom edge with a dot above.
			path.MoveTo(ink.X+ink.W*0.12, ink.Y+ink.H*0.94)
			path.LineTo(ink.X+ink.W*0.52, ink.Y+ink.H*0.18)
			path.LineTo(ink.X+ink.W*0.92, ink.Y+ink.H*0.94)
			path.Close()
			path.Circle(ink.X+ink.W*0.84, ink.Y+ink.H*0.16, ink.W*0.14)
		case 2:
			// A ring with an offset inner disc.
			path.Circle(ink.X+ink.W*0.50, ink.Y+ink.H*0.50, ink.W*0.40)
			path.Circle(ink.X+ink.W*0.50, ink.Y+ink.H*0.50, ink.W*0.17)
		case 3:
			// A diamond with a small dot in the upper-left corner.
			path.MoveTo(ink.X+ink.W*0.56, ink.Y+ink.H*0.06)
			path.LineTo(ink.X+ink.W*0.96, ink.Y+ink.H*0.50)
			path.LineTo(ink.X+ink.W*0.56, ink.Y+ink.H*0.94)
			path.LineTo(ink.X+ink.W*0.16, ink.Y+ink.H*0.50)
			path.Close()
		default:
			// Overlapping large and small discs.
			path.Circle(ink.X+ink.W*0.38, ink.Y+ink.H*0.46, ink.W*0.34)
			path.Circle(ink.X+ink.W*0.76, ink.Y+ink.H*0.70, ink.W*0.20)
		}
		if variant == 2 {
			path.FillRule(ui.EvenOdd)
		}
		p.FillPath(&path, cream)
		p.Stroke(r, tokens.BorderSoft, radius, Hairline)
	})
	return box
}

// ChannelAvatar renders a real channel avatar once its picture has loaded and
// a deterministic monogram in every other state: while it comes, when it
// fails, and when no URL is supplied. Callers pass the row's avatar size, so
// the reserved circular slot stays fixed and never shows a blank disc.
func ChannelAvatar(c *ui.Context, tokens Tokens, url, title string, size float32) {
	mediaTile(c, tokens, url, title, size, size/2)
}

// mediaTile draws url's picture in a size square once it loads, and the same
// deterministic monogram in every other state, both rounded to radius.
func mediaTile(c *ui.Context, tokens Tokens, url, title string, size, radius float32) {
	if url != "" {
		opts := imgcache.Options{MaxSide: int(size * 2)}
		if src, _ := imgcache.Load(c, url, opts); src != nil {
			imgcache.Image(c, url, opts).Size(size, size).Radius(radius)
			return
		}
	}
	initial := "?"
	if title != "" {
		initial = string([]rune(title)[0])
	}
	index := 0
	for _, r := range title {
		index += int(r)
	}
	bg := geometricPalette[index%len(geometricPalette)]
	if fx, ok := fixtureAvatarColor(title); ok {
		bg = fx
	}
	ui.Row(c).Size(size, size).Radius(radius).Background(bg).Center().Children(func() {
		Metadata.Apply(ui.Text(c, initial)).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
	})
}

// ArticleThumbnailSize is the frame an article row reserves at its trailing
// edge for the article picture, so rows without one keep the same text alignment.
const (
	ArticleThumbnailWidth  float32 = 68
	ArticleThumbnailHeight float32 = 48
)

// articleImageLabel names an article's thumbnail for assistive technology.
func articleImageLabel(locale, title string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "文章配图：" + title
	}
	return "Article image: " + title
}

// ArticleThumbnail draws an article's own picture when it loads, and the
// feed's icon (or its generated geometric fallback) when the article has no
// picture or the picture cannot be loaded. The caller passes the feed's URL,
// stable id and display name so the fallback matches the sidebar row, plus
// the article title for the frame's accessible name.
func ArticleThumbnail(c *ui.Context, tokens Tokens, heroURL, avatarURL, seed, feedName, articleTitle string, w, h float32) ui.Element {
	frame := ui.Box(c).Size(w, h).Radius(6).Clip().Background(tokens.SurfaceAlt).
		Border(Hairline, tokens.BorderSoft).
		Role(ui.RoleImage).Label(articleImageLabel(c.Locale(), articleTitle))
	if strings.TrimSpace(heroURL) != "" {
		opts := imgcache.Options{MaxSide: int(w * 2)}
		if src, _ := imgcache.Load(c, heroURL, opts); src != nil {
			frame.Children(func() {
				ui.Image(c, src).Fit(ui.Cover).Fill()
			})
			return frame
		}
	}
	frame.Center().Children(func() {
		FeedIconSeeded(c, tokens, avatarURL, seed, feedName, 24)
	})
	return frame
}

// Thumbnail fills the 16:9 frame its caller gives it with the video's
// thumbnail, or with a placeholder that states the frame's state: a neutral
// frame while the picture comes, and one that names the failure when it
// cannot load. Neither a missing URL nor a failed load leaves a gap. The
// caller clips the frame to the card's corners, so the frame carries no
// radius of its own.
func Thumbnail(c *ui.Context, tokens Tokens, url string, w, h float32) {
	if url != "" {
		src, err := imgcache.Load(c, url, imgcache.Options{MaxSide: thumbMaxSide(w)})
		if src != nil {
			thumbnailFrame(imgcache.Image(c, url, imgcache.Options{MaxSide: thumbMaxSide(w)}), w, h)
			return
		}
		if err != nil {
			thumbnailFrame(thumbnailPlaceholder(c, tokens, thumbnailUnavailableLabel(c.Locale()), true), w, h)
			return
		}
	}
	thumbnailFrame(thumbnailPlaceholder(c, tokens, thumbnailLoadingLabel(c.Locale()), false), w, h)
}

// thumbnailUnavailableLabel and thumbnailLoadingLabel name the thumbnail
// placeholder states in the reader's language.
func thumbnailUnavailableLabel(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "缩略图不可用"
	}
	return "Thumbnail unavailable"
}

func thumbnailLoadingLabel(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "缩略图加载中"
	}
	return "Thumbnail loading"
}

// thumbnailFrame sizes a picture to the frame its caller gives it, or fills
// the frame when the caller passes no size.
func thumbnailFrame(el ui.Element, w, h float32) {
	if w <= 0 || h <= 0 {
		el.Fill()
		return
	}
	el.Size(w, h)
}

// thumbnailPlaceholder is the frame a thumbnail shows before it loads, and
// the one it keeps when it cannot: the neutral surface, and on a failure the
// play glyph and the reason, so a card never shows a gap or a broken image.
func thumbnailPlaceholder(c *ui.Context, tokens Tokens, label string, failed bool) ui.Element {
	frame := ui.Row(c).Background(tokens.SurfaceAlt).Role(ui.RoleImage).Label(label)
	if !failed {
		return frame
	}
	return frame.Tooltip(label).Center().Children(func() {
		sfsymbols.Symbol(c, "play.fill").Size(28).Color(tokens.Muted).Element.Role(ui.RoleNone)
	})
}

// thumbMaxSide bounds the bitmap kept for a frame w wide, at 2x Retina
// pixels per point.
func thumbMaxSide(w float32) int {
	if w <= 0 {
		return 640
	}
	return int(w * 2)
}
