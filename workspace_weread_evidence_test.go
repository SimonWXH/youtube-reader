package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

func saveEvidencePNG(t *testing.T, tt *ui.Tester, dir, name string) string {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatalf("nil screenshot for %s", name)
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

// TestWereadPhase2Evidence captures the 4 WeRead tabs across Light/Dark x zh/en
// plus 0%/50%/100% animation keyframes for hmPop, barGrowY, and barGrowX under
// ReduceMotion off and on, asserting MD5 uniqueness.
func TestWereadPhase2Evidence(t *testing.T) {
	dir := os.Getenv("FOLIO_WEREAD_EVIDENCE_DIR")
	if dir == "" {
		t.Skip("FOLIO_WEREAD_EVIDENCE_DIR not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	now := time.Now()
	books := []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "穷查理宝典：查理·芒格智慧箴言录", Author: "彼得·考夫曼", Category: "个人成长", ReadingProgress: 78, ReadingTime: 32400, NoteCount: 84, Sort: 400, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b2"), BookID: "b2", Title: "中国文化要义", Author: "梁漱溟", Category: "历史文化", ReadingProgress: 64, ReadingTime: 18000, NoteCount: 42, Sort: 300, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b3"), BookID: "b3", Title: "道氏理论（专业解读版）", Author: "罗伯特·雷亚", Category: "经济理财", ReadingProgress: 92, ReadingTime: 25200, NoteCount: 31, Sort: 200, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b4"), BookID: "b4", Title: "我的情报与外交生涯", Author: "熊向晖", Category: "人物传记", ReadingProgress: 100, Finished: true, ReadingTime: 14400, NoteCount: 19, Sort: 100, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b5"), BookID: "b5", Title: "置身事内：中国政府与经济发展", Author: "兰小欢", Category: "经济理财", ReadingProgress: 52, ReadingTime: 9600, NoteCount: 28, Sort: 90, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b6"), BookID: "b6", Title: "秋园", Author: "杨本芬", Category: "文学", ReadingProgress: 100, Finished: true, ReadingTime: 7200, NoteCount: 15, Sort: 80, UpdatedAt: 100},
	}
	if err := a.Store.SaveWereadBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	notes := []core.WereadNote{
		{ID: core.NewWereadHighlightID("h1"), BookID: "b1", Kind: core.WereadHighlight, Content: "如果我知道我会死在哪里，那我就永远不去那个地方。", ChapterName: "第一讲", CreateTime: now.AddDate(0, 0, -2).UnixMilli(), UpdatedAt: 1},
		{ID: core.NewWereadHighlightID("h2"), BookID: "b2", Kind: core.WereadHighlight, Content: "文化就是吾人生活所依靠之一切。", ChapterName: "第一章", CreateTime: now.AddDate(0, 0, -5).UnixMilli(), UpdatedAt: 1},
		{ID: core.NewWereadReviewID("r1"), BookID: "b3", Kind: core.WereadThought, Content: "趋势一旦确立，便倾向于延续，直到出现明确的反转信号。", ChapterName: "第四章", CreateTime: now.AddDate(0, 0, -9).UnixMilli(), UpdatedAt: 1},
		{ID: core.NewWereadHighlightID("h3"), BookID: "b6", Kind: core.WereadHighlight, Content: "一生中经历的磨难，最后都成了岁月里的光。", ChapterName: "尾声", CreateTime: now.AddDate(0, 0, -14).UnixMilli(), UpdatedAt: 1},
	}
	if err := a.Store.SaveWereadNotes(ctx, notes); err != nil {
		t.Fatal(err)
	}
	var days []core.WereadReadingDay
	for i := 0; i < 90; i++ {
		d := now.AddDate(0, 0, -i)
		sec := int64(((i*37)%180 + 15) * 60)
		if i%3 == 0 {
			days = append(days, core.WereadReadingDay{BookID: books[i%len(books)].BookID, Day: wereadDayFromTime(d), Seconds: sec})
		}
	}
	if err := a.Store.SaveWereadReadingDays(ctx, days); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}

	w.selectWorkspace(WorkspaceWeChatNotes)
	a.Settings.ReduceMotion = true

	seen := map[string]string{}
	tabs := []string{"today", "review", "shelf", "stats"}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, loc := range []struct{ code, tag string }{{"zh-Hans", "zh"}, {"en", "en"}} {
			tt := ui.NewTester(w.shell, 1280, 808)
			tt.SetDark(dark)
			tt.SetLocale(loc.code)
			for _, tab := range tabs {
				a.WereadTab = tab
				if tab == "stats" {
					a.WereadStatsRange = "year"
				}
				a.WereadDetailOpen = false
				tt.Frame()
				name := fmt.Sprintf("weread-%s-%s-%s.png", tab, theme, loc.tag)
				sum := saveEvidencePNG(t, tt, dir, name)
				if prev, dup := seen[sum]; dup {
					t.Fatalf("DUPLICATE MD5 %s between %s and %s", sum, prev, name)
				}
				seen[sum] = name
				t.Logf("EVIDENCE %s md5=%s", name, sum)
			}
		}
	}

	// Animation keyframes: ReduceMotion=false (0%, 50%, 100%)
	a.Settings.ReduceMotion = false
	a.WereadTab = "stats"
	a.WereadStatsRange = "year"
	ttAnim := ui.NewTester(w.shell, 1280, 808)
	ttAnim.SetDark(false)
	ttAnim.SetLocale("zh-Hans")
	ttAnim.Frame()
	baseStart := w.workspaceStates[WorkspaceWeChatNotes].AnimStart
	animSums := map[string]string{}
	for _, kf := range []struct {
		label  string
		offset time.Duration
	}{
		{"000", 0},
		{"050", 200 * time.Millisecond},
		{"100", 1500 * time.Millisecond},
	} {
		st := w.workspaceStates[WorkspaceWeChatNotes]
		st.AnimStart = baseStart.Add(-kf.offset)
		w.workspaceStates[WorkspaceWeChatNotes] = st
		ttAnim.Frame()
		name := fmt.Sprintf("anim-stats-motion-on-%s.png", kf.label)
		sum := saveEvidencePNG(t, ttAnim, dir, name)
		animSums[kf.label] = sum
		t.Logf("ANIM %s md5=%s", name, sum)
	}
	if animSums["000"] == animSums["100"] {
		t.Fatalf("ReduceMotion=false: 0%% and 100%% keyframes are identical (%s)", animSums["000"])
	}

	// Animation keyframes: ReduceMotion=true (0% and 100% must match)
	a.Settings.ReduceMotion = true
	rmSums := map[string]string{}
	for _, kf := range []struct {
		label  string
		offset time.Duration
	}{
		{"000", 0},
		{"100", 1500 * time.Millisecond},
	} {
		st := w.workspaceStates[WorkspaceWeChatNotes]
		st.AnimStart = time.Now().Add(-kf.offset)
		w.workspaceStates[WorkspaceWeChatNotes] = st
		ttAnim.Frame()
		name := fmt.Sprintf("anim-stats-reduce-motion-%s.png", kf.label)
		sum := saveEvidencePNG(t, ttAnim, dir, name)
		rmSums[kf.label] = sum
		t.Logf("REDUCE_MOTION %s md5=%s", name, sum)
	}
	if rmSums["000"] != rmSums["100"] {
		t.Fatalf("ReduceMotion=true: 0%% (%s) and 100%% (%s) keyframes should be identical", rmSums["000"], rmSums["100"])
	}
}
