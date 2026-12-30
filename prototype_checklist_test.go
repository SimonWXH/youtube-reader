package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// parityChecklistDoc mirrors docs/design/parity/prototype-checklist.json: the
// canonical inventory of prototype views, states, popovers, themes and motion
// captures every parity round must render from the design prototypes.
type parityChecklistDoc struct {
	Version     int                   `json:"version"`
	Title       string                `json:"title"`
	Description string                `json:"description"`
	Source      string                `json:"source"`
	ExcludedIDs []string              `json:"excluded_ids"`
	Counts      map[string]int        `json:"counts"`
	Items       []parityChecklistItem `json:"items"`
}

type parityChecklistItem struct {
	ID                 string `json:"id"`
	Platform           string `json:"platform"`
	Section            string `json:"section"`
	Name               string `json:"name"`
	Trigger            string `json:"trigger"`
	Selector           string `json:"selector"`
	IsMotion           bool   `json:"is_motion"`
	ExcludedForAndroid bool   `json:"excluded_for_android"`
	ExclusionReason    string `json:"exclusion_reason"`
	Gesture            string `json:"gesture,omitempty"`
}

func loadParityChecklist(t *testing.T) parityChecklistDoc {
	t.Helper()
	path := filepath.Join("docs", "design", "parity", "prototype-checklist.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read prototype checklist: %v", err)
	}
	var doc parityChecklistDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode prototype checklist: %v", err)
	}
	return doc
}

// TestPrototypeChecklistCoversHighFrequencyRegressions pins the inventory that
// past rounds missed by spot-checking: every workspace, six-state coverage,
// reader states, settings panes, popovers/sheets/toasts, palettes/languages,
// Reduce Motion and motion captures. If a future prototype replaces or adds a
// view, this test fails until the checklist is updated deliberately.
func TestPrototypeChecklistCoversHighFrequencyRegressions(t *testing.T) {
	doc := loadParityChecklist(t)
	if doc.Version != 1 {
		t.Fatalf("checklist version = %d, want 1", doc.Version)
	}
	if doc.Title == "" || doc.Description == "" || doc.Source == "" {
		t.Fatal("checklist metadata is incomplete")
	}
	itemsByID := map[string]parityChecklistItem{}
	sectionCounts := map[string]int{}
	motionByPlatform := map[string]int{}
	excludedIDs := []string{}
	for _, item := range doc.Items {
		if item.ID == "" || item.Platform == "" || item.Section == "" || item.Name == "" || item.Trigger == "" || item.Selector == "" {
			t.Fatalf("checklist item has an empty required field: %+v", item)
		}
		if _, dup := itemsByID[item.ID]; dup {
			t.Fatalf("duplicate checklist id %q", item.ID)
		}
		if item.Platform != "macOS" && item.Platform != "Android" {
			t.Fatalf("item %s has unknown platform %q", item.ID, item.Platform)
		}
		itemsByID[item.ID] = item
		sectionCounts[item.Platform+" / "+item.Section]++
		if item.IsMotion {
			motionByPlatform[item.Platform]++
		}
		if item.ExcludedForAndroid {
			if item.ExclusionReason == "" {
				t.Fatalf("excluded item %s has no exclusion reason", item.ID)
			}
			excludedIDs = append(excludedIDs, item.ID)
		}
	}

	wantCounts := map[string]int{
		"total":                162,
		"macos":                76,
		"android":              86,
		"motion":               21,
		"macos_motion":         6,
		"android_motion":       15,
		"excluded_for_android": 1,
	}
	if len(doc.Items) != wantCounts["total"] {
		t.Fatalf("checklist has %d items, want %d", len(doc.Items), wantCounts["total"])
	}
	for key, want := range wantCounts {
		if got := doc.Counts[key]; got != want {
			t.Fatalf("checklist counts[%q] = %d, want %d", key, got, want)
		}
	}
	if motionByPlatform["macOS"] != wantCounts["macos_motion"] || motionByPlatform["Android"] != wantCounts["android_motion"] {
		t.Fatalf("motion counts = %v, want macOS %d Android %d", motionByPlatform, wantCounts["macos_motion"], wantCounts["android_motion"])
	}
	if len(excludedIDs) != 1 || excludedIDs[0] != "and-motion-slowmo-035x" {
		t.Fatalf("excluded ids = %v, want [and-motion-slowmo-035x]", excludedIDs)
	}
	if len(doc.ExcludedIDs) != 1 || doc.ExcludedIDs[0] != excludedIDs[0] {
		t.Fatalf("checklist excluded_ids = %v, want %v", doc.ExcludedIDs, excludedIDs)
	}

	wantSections := map[string]int{
		"macOS / 工作区与主视图":    25,
		"macOS / 六态覆盖":       10,
		"macOS / 设置子页":       7,
		"macOS / 弹窗、弹层与菜单":   11,
		"macOS / 主题、语言与配色":   15,
		"macOS / 组件状态与动效":    8,
		"Android / 工作区与标签":   23,
		"Android / 六态覆盖":     10,
		"Android / 设置与二级子页":  8,
		"Android / 底部工作表与菜单": 11,
		"Android / 主题、语言与配色": 19,
		"Android / 组件状态与动效":  15,
	}
	for section, want := range wantSections {
		if got := sectionCounts[section]; got != want {
			t.Fatalf("section %q has %d items, want %d", section, got, want)
		}
	}

	// Problem categories from rounds 1 and 2 that must stay explicit rows.
	requiredIDs := []string{
		// Workspaces
		"mac-videos-unwatched", "mac-rss-unread", "mac-rl-all", "mac-weread-today",
		"and-videos-unwatched", "and-rss-unread", "and-rl-all", "and-weread-today",
		// Reader layouts and rails contexts
		"mac-rss-reader-ai", "mac-rl-all", "mac-rl-maximized", "and-rss-reader", "and-rss-reader-ai",
		// Six content states
		"mac-state-loading-videos", "mac-state-loading-list", "mac-state-empty-videos",
		"mac-state-empty-rss", "mac-state-empty-rl", "mac-state-empty-weread",
		"mac-state-quiet-videos", "mac-state-quiet-rss", "mac-state-error-videos",
		"mac-state-offline-videos",
		"and-state-loading-videos", "and-state-loading-rss", "and-state-empty-videos",
		"and-state-empty-rss", "and-state-empty-rl", "and-state-empty-weread",
		"and-state-quiet-videos", "and-state-quiet-rss", "and-state-error-videos",
		"and-state-offline-videos",
		// Settings, popovers, sheets, menus and toasts
		"mac-set-general", "mac-set-appearance", "mac-set-api", "mac-set-reading",
		"mac-set-backups", "mac-set-notifications", "mac-set-about",
		"mac-popover-menubar", "mac-popover-aa", "mac-modal-cmd", "mac-toast",
		"and-settings-home", "and-set-appearance", "and-set-dock", "and-set-sync",
		"and-set-reading", "and-set-api", "and-set-ai", "and-set-about",
		"and-sheet-aa", "and-sheet-channels", "and-sheet-rss-feeds", "and-sheet-sync",
		"and-sheet-confirm-read-videos", "and-sheet-confirm-read-rss",
		"and-sheet-confirm-delete-rl", "and-dd-theme", "and-dd-palette", "and-dd-style",
		"and-toast",
		// Theme palettes, reading themes, languages, Reduce Motion
		"mac-theme-dark", "mac-lang-en", "mac-motion-reduce",
		"mac-pal-midnight", "mac-pal-forest", "mac-pal-sunset", "mac-pal-rose",
		"mac-pal-lavender", "mac-pal-slate", "mac-pal-ocean",
		"mac-rt-soft", "mac-rt-slate", "mac-rt-ink", "mac-rt-night",
		"and-theme-dark", "and-theme-amoled-dark", "and-theme-amoled-light", "and-lang-en",
		"and-fontscale-13", "and-motion-reduce",
		"and-pal-midnight", "and-pal-forest", "and-pal-sunset", "and-pal-rose",
		"and-pal-lavender", "and-pal-slate", "and-pal-ocean",
		"and-style-vibrant", "and-style-expressive", "and-style-neutral",
		"and-rt-soft", "and-rt-slate", "and-rt-ink", "and-rt-night",
		// Motion captures
		"mac-motion-refresh", "mac-motion-ai-stream", "mac-motion-reduce",
		"and-motion-refresh", "and-motion-ai-stream", "and-motion-reduce",
		"and-motion-slowmo-035x",
		// Gesture motion captures
		"and-motion-gesture-dock", "and-motion-gesture-pager", "and-motion-gesture-topbar",
		"and-motion-gesture-readlater", "and-motion-gesture-reorder", "and-motion-gesture-rail",
		"and-motion-gesture-sheet", "and-motion-gesture-back",
	}
	for _, id := range requiredIDs {
		if _, ok := itemsByID[id]; !ok {
			t.Fatalf("checklist is missing required item %q", id)
		}
	}

	// Gesture motion rows must name the touch gesture the evidence gate checks.
	wantGestures := map[string]string{
		"and-motion-refresh":           "swipe_down",
		"and-motion-gesture-dock":      "double_click",
		"and-motion-gesture-pager":     "swipe_left",
		"and-motion-gesture-topbar":    "swipe_up",
		"and-motion-gesture-readlater": "swipe_left",
		"and-motion-gesture-reorder":   "drag",
		"and-motion-gesture-rail":      "drag",
		"and-motion-gesture-sheet":     "swipe_down",
		"and-motion-gesture-back":      "back",
	}
	for id, want := range wantGestures {
		item, ok := itemsByID[id]
		if !ok {
			t.Fatalf("checklist is missing gesture item %q", id)
		}
		if !item.IsMotion {
			t.Fatalf("gesture item %q must be is_motion", id)
		}
		if item.Gesture != want {
			t.Fatalf("gesture item %q gesture = %q, want %q", id, item.Gesture, want)
		}
	}

	// All four workspaces are present on both platforms; empty/quiet/loading/
	// error/offline groups are present with the four empty contexts.
	requirePrefix := func(prefix string, want int) {
		t.Helper()
		count := 0
		for id := range itemsByID {
			if strings.HasPrefix(id, prefix) {
				count++
			}
		}
		if count != want {
			t.Fatalf("checklist has %d items with prefix %q, want %d", count, prefix, want)
		}
	}
	requirePrefix("mac-state-empty-", 4)
	requirePrefix("and-state-empty-", 4)
	requirePrefix("mac-state-quiet-", 2)
	requirePrefix("and-state-quiet-", 2)
	requirePrefix("mac-state-loading-", 2)
	requirePrefix("and-state-loading-", 2)
}

// TestPrototypeChecklistSelectorsExistInPrototypeHTML is the prototype render
// checklist test: every row's selector hook must still exist in the matching
// clean prototype HTML, and every local asset the prototypes reference must be
// present. A renamed class, id, attribute or JS hook fails the gate before a
// round starts rendering stale rows.
func TestPrototypeChecklistSelectorsExistInPrototypeHTML(t *testing.T) {
	doc := loadParityChecklist(t)
	root := filepath.Join("docs", "design", "folio-clean-prototypes")
	htmlByPlatform := map[string]string{}
	for platform, name := range map[string]string{
		"macOS":   "folio-macos-clean.html",
		"Android": "folio-android-clean.html",
	} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if len(data) < 100_000 {
			t.Fatalf("%s is unexpectedly small (%d bytes)", name, len(data))
		}
		htmlByPlatform[platform] = string(data)
	}

	missing := []string{}
	for _, item := range doc.Items {
		src := htmlByPlatform[item.Platform]
		for _, alternative := range splitSelectorAlternatives(item.Selector) {
			for _, token := range missingSelectorTokens(alternative, src) {
				missing = append(missing, item.ID+" selector "+item.Selector+" missing "+token)
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("prototype checklist selectors are stale:\n%s", strings.Join(missing, "\n"))
	}

	assetPattern := regexp.MustCompile(`assets/[A-Za-z0-9_./-]+`)
	seenAssets := map[string]bool{}
	for platform, html := range htmlByPlatform {
		for _, ref := range assetPattern.FindAllString(html, -1) {
			if seenAssets[ref] {
				continue
			}
			seenAssets[ref] = true
			if _, err := os.Stat(filepath.Join(root, ref)); err != nil {
				t.Fatalf("%s prototype references missing local asset %q: %v", platform, ref, err)
			}
		}
	}
	for _, font := range []string{"Geist-Regular.woff2", "Geist-Medium.woff2", "Geist-SemiBold.woff2"} {
		if _, err := os.Stat(filepath.Join(root, "assets", "fonts", font)); err != nil {
			t.Fatalf("missing prototype font %s: %v", font, err)
		}
	}
}

// TestPrototypeHighFrequencyTrapsArePinnedInPrototypes guards the exact
// prototype mechanics behind the missed round-2 rows: the 9-tick left reader
// rail, the scroll-to-hide Android top chrome thresholds, reader topbar,
// Reduce Motion hooks, toasts/popovers and empty/quiet/loading state hooks.
func TestPrototypeHighFrequencyTrapsArePinnedInPrototypes(t *testing.T) {
	root := filepath.Join("docs", "design", "folio-clean-prototypes")
	readPrototype := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(data)
	}
	mac := readPrototype("folio-macos-clean.html")
	android := readPrototype("folio-android-clean.html")

	macHooks := []string{
		// Reader left 9-tick progress & highlights rail
		"Array.from({ length: 9 })",
		".mac-tick-rail",
		"opacity: 0.28",
		"width: 24px; height: 108px;",
		".mac-tick-rail.left .mac-tick-line { width: 8px; }",
		".mac-tick-btn.is-hl .mac-tick-line { width: 13px; background: #e0aa06; opacity: 1; }",
		"Math.abs(h.frac - frac) < 0.08",
		".mac-tick-btn:hover .mac-tick-line { width: 18px;",
		".mac-tick-rail.left { left: 10px; }",
		"top: 56%",
		// Reader topbar & auto-hide in maximized Read Later
		".reader-topbar",
		".reader-topbar.is-auto-hidden",
		"toggleMaximize",
		// Popovers, menu bar, toast, states, Reduce Motion, fixtures
		"id=\"mb-popover\"",
		"id=\"mac-toast-stack\"",
		`id="set-rm"`,
		"data-reduce-motion=\"true\"",
		".state-banner.offline",
		".quiet-card",
		".skel",
		"setViewState",
	}
	androidHooks := []string{
		// Reader left 9-tick progress rail and right outline rail
		"length: 9",
		"id=\"tick-rail-left\"",
		"id=\"tick-rail-right\"",
		"left: 9-tick progress + highlights",
		// Scroll-to-hide top chrome thresholds and reset rules
		"function setTopbarHidden",
		"function handleFeedScroll",
		"function resetTopbarScroll",
		"topbar-hidden",
		"wsScrollAccum > 18 && st > 28",
		"wsScrollAccum < -14",
		"st <= 8",
		"maxScroll <= 8",
		"st >= maxScroll - 2",
		"state.searchOpen || st <= 8",
		// States, sheets, snackbar, Reduce Motion
		".inline-banner",
		"state.viewState === 'offline'",
		"quiet-card",
		"state-pane",
		"function openSheet",
		"function showToast",
		"id=\"snackbar\"",
		".reduce-motion .top-chrome > .app-topbar",
		".reduce-motion .ptr-indicator.is-refreshing svg { animation: none; }",
		"is-streaming",
	}
	assertHooks := func(label, src string, hooks []string) {
		t.Helper()
		for _, hook := range hooks {
			if !strings.Contains(src, hook) {
				t.Errorf("%s prototype no longer contains pinned hook %q", label, hook)
			}
		}
	}
	assertHooks("macOS", mac, macHooks)
	assertHooks("Android", android, androidHooks)
}

func splitSelectorAlternatives(selector string) []string {
	commaOrSlash := regexp.MustCompile(`\s*,\s*|\s+/\s+`)
	parts := commaOrSlash.Split(strings.TrimSpace(selector), -1)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func hasEqOutsideBrackets(s string) bool {
	depth := 0
	for _, ch := range s {
		switch ch {
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case '=':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

var (
	selectorAtomPattern    = regexp.MustCompile(`(^|[^A-Za-z0-9_-])|(\[[^\]]+\]|#[A-Za-z0-9_-]+|\.[A-Za-z0-9_-]+|[A-Za-z_][A-Za-z0-9_-]*)`)
	selectorPseudoSuffix   = regexp.MustCompile(`:(hover|active|focus-visible|focus|before|after)$`)
	selectorAttributeName  = regexp.MustCompile(`^([A-Za-z0-9_:-]+)`)
	selectorAttributeValue = regexp.MustCompile(`([A-Za-z0-9_:-]+)(?:[~^$*|]?=)?(?:"([^"]*)"|'([^']*)')?`)
	selectorCompoundAtom   = regexp.MustCompile(`\[[^\]]+\]|#[A-Za-z0-9_-]+|\.[A-Za-z0-9_-]+|[A-Za-z_][A-Za-z0-9_-]*`)
)

func missingSelectorTokens(alternative, src string) []string {
	alt := strings.TrimSpace(alternative)
	if alt == "" {
		return nil
	}
	// Raw JS/call hooks or assignments such as openSheet('aa') / motionSpeed=0.35.
	if strings.Contains(alt, "(") || hasEqOutsideBrackets(alt) {
		if strings.Contains(src, alt) {
			return nil
		}
		return []string{alt}
	}
	alt = selectorPseudoSuffix.ReplaceAllString(alt, "")
	compounds := splitDescendantCompounds(alt)
	missing := []string{}
	for _, compound := range compounds {
		for _, token := range selectorCompoundAtom.FindAllString(compound, -1) {
			switch {
			case strings.HasPrefix(token, "["):
				inner := strings.TrimSuffix(strings.TrimPrefix(token, "["), "]")
				attrMatch := selectorAttributeName.FindStringSubmatch(inner)
				if len(attrMatch) < 2 {
					missing = append(missing, token)
					continue
				}
				attr := attrMatch[1]
				if !strings.Contains(src, attr) {
					missing = append(missing, token)
					continue
				}
				valueMatch := selectorAttributeValue.FindStringSubmatch(inner)
				value := ""
				if len(valueMatch) >= 4 {
					if valueMatch[2] != "" {
						value = valueMatch[2]
					} else {
						value = valueMatch[3]
					}
				}
				if value != "" && !containsAny(src,
					attr+`="`+value+`"`,
					attr+`='`+value+`'`,
					`"`+value+`"`,
					`'`+value+`'`,
				) {
					missing = append(missing, token)
				}
			case strings.HasPrefix(token, "#"):
				name := strings.TrimPrefix(token, "#")
				if !containsAny(src,
					`id="`+name+`"`,
					`id='`+name+`'`,
					`getElementById('`+name+`')`,
					`getElementById("`+name+`")`,
				) {
					missing = append(missing, token)
				}
			case strings.HasPrefix(token, "."):
				name := strings.TrimPrefix(token, ".")
				boundary := regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9_-])`)
				if !boundary.MatchString(src) {
					missing = append(missing, token)
				}
			default:
				if !strings.Contains(src, token) {
					missing = append(missing, token)
				}
			}
		}
	}
	return missing
}

func splitDescendantCompounds(s string) []string {
	out := []string{}
	var buf strings.Builder
	depth := 0
	for _, ch := range s {
		switch ch {
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		}
		if ch == ' ' && depth == 0 {
			if buf.Len() > 0 {
				out = append(out, buf.String())
				buf.Reset()
			}
			continue
		}
		buf.WriteRune(ch)
	}
	if buf.Len() > 0 {
		out = append(out, buf.String())
	}
	return out
}

func containsAny(haystack string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			return true
		}
	}
	return false
}
