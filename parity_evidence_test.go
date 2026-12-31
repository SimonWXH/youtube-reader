package main

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// parityFixture builds a complete miniature round-3 evidence directory:
// manifest + canonical checklist + one matrix covering every required item,
// with unique screenshots/pair images and full motion evidence for the motion
// row. Individual gate tests mutate one aspect at a time.
type parityFixture struct {
	t             *testing.T
	dir           string
	manifestPath  string
	checklistPath string
	matrixPath    string
	manifest      map[string]any
	checklist     map[string]any
	matrix        map[string]any
}

func parityScriptPath(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	script := filepath.Join(wd, "Scripts", "validate-parity-evidence.py")
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("validator script missing: %v", err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatalf("python3 is required to run the parity evidence gate: %v", err)
	}
	return script
}

func writeSolidPNG(t *testing.T, path string, width, height int, r, g, b uint8) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fill := color.RGBA{R: r, G: g, B: b, A: 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			// A small deterministic gradient keeps each fixture byte-unique
			// while staying trivial to decode.
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((int(r) + x) % 256),
				G: uint8((int(g) + y) % 256),
				B: uint8((int(b) + x + y) % 256),
				A: 255,
			})
		}
	}
	img.SetRGBA(0, 0, fill)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileMD5AndSize(t *testing.T, path string) (string, int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:]), len(data)
}

func newParityFixture(t *testing.T) *parityFixture {
	t.Helper()
	dir := t.TempDir()
	f := &parityFixture{
		t:             t,
		dir:           dir,
		manifestPath:  filepath.Join(dir, "manifest.json"),
		checklistPath: filepath.Join(dir, "checklist.json"),
		matrixPath:    filepath.Join(dir, "parity-matrix.json"),
	}
	writeSolidPNG(t, filepath.Join(dir, "screenshots", "mac-rl-all.png"), 120, 90, 10, 20, 30)
	writeSolidPNG(t, filepath.Join(dir, "screenshots", "mac-toast.png"), 120, 90, 40, 50, 60)
	writeSolidPNG(t, filepath.Join(dir, "screenshots", "and-motion-slowmo-035x.png"), 100, 90, 70, 80, 90)
	writeSolidPNG(t, filepath.Join(dir, "pairs", "mac-rl-all-pair.png"), 240, 90, 100, 110, 120)
	writeSolidPNG(t, filepath.Join(dir, "pairs", "mac-toast-pair.png"), 240, 90, 130, 140, 150)
	writeSolidPNG(t, filepath.Join(dir, "motion", "mac-toast-00.png"), 64, 64, 1, 2, 3)
	writeSolidPNG(t, filepath.Join(dir, "motion", "mac-toast-50.png"), 64, 64, 4, 5, 6)
	writeSolidPNG(t, filepath.Join(dir, "motion", "mac-toast-100.png"), 64, 64, 7, 8, 9)
	writeSolidPNG(t, filepath.Join(dir, "motion", "mac-toast-rm.png"), 64, 64, 10, 11, 12)
	if err := os.WriteFile(filepath.Join(dir, "motion", "mac-toast.mov"), []byte("sample motion recording bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	manifestItem := func(id, platform, section, file string, motion, excluded bool) map[string]any {
		path := filepath.Join(dir, file)
		digest, size := fileMD5AndSize(t, path)
		item := map[string]any{
			"id":                   id,
			"platform":             platform,
			"section":              section,
			"name":                 id,
			"trigger":              "trigger",
			"selector":             ".hook",
			"file":                 file,
			"md5":                  digest,
			"bytes":                size,
			"width":                0,
			"height":               0,
			"is_motion":            motion,
			"excluded_for_android": excluded,
			"exclusion_reason":     "",
		}
		if id == "mac-rl-all" {
			item["width"], item["height"] = 120, 90
		} else if id == "mac-toast" {
			item["width"], item["height"] = 120, 90
		} else {
			item["width"], item["height"] = 100, 90
		}
		if excluded {
			item["exclusion_reason"] = "prototype debug-only capture"
		}
		return item
	}
	items := []any{
		manifestItem("mac-rl-all", "macOS", "工作区与主视图", "screenshots/mac-rl-all.png", false, false),
		manifestItem("mac-toast", "macOS", "弹窗、弹层与菜单", "screenshots/mac-toast.png", true, false),
		manifestItem("and-motion-slowmo-035x", "Android", "组件状态与动效", "screenshots/and-motion-slowmo-035x.png", true, true),
	}
	f.manifest = map[string]any{
		"generated_at": "2026-12-30T12:00:00",
		"excluded_ids": []any{"and-motion-slowmo-035x"},
		"totals": map[string]any{
			"all":                  3,
			"macos":                2,
			"android":              1,
			"motion_total":         2,
			"motion_macos":         1,
			"motion_android":       1,
			"excluded_for_android": 1,
			"unique_md5":           3,
			"duplicate_groups":     0,
			"missing_files":        0,
		},
		"errors": []any{},
		"items":  items,
	}
	f.checklist = map[string]any{
		"version":      1,
		"title":        "fixture checklist",
		"description":  "fixture",
		"source":       "fixture",
		"excluded_ids": []any{"and-motion-slowmo-035x"},
		"counts":       map[string]any{"total": 3},
		"items": []any{
			map[string]any{"id": "mac-rl-all", "platform": "macOS", "section": "工作区与主视图", "name": "mac-rl-all", "trigger": "trigger", "selector": ".hook", "is_motion": false, "excluded_for_android": false, "exclusion_reason": ""},
			map[string]any{"id": "mac-toast", "platform": "macOS", "section": "弹窗、弹层与菜单", "name": "mac-toast", "trigger": "trigger", "selector": ".hook", "is_motion": true, "excluded_for_android": false, "exclusion_reason": ""},
			map[string]any{"id": "and-motion-slowmo-035x", "platform": "Android", "section": "组件状态与动效", "name": "and-motion-slowmo-035x", "trigger": "trigger", "selector": ".hook", "is_motion": true, "excluded_for_android": true, "exclusion_reason": "prototype debug-only capture"},
		},
	}
	f.matrix = map[string]any{
		"round":          3,
		"open_followups": []any{},
		"blocked_count":  0,
		"rows": []any{
			map[string]any{
				"id":           "mac-rl-all",
				"platform":     "macOS",
				"status":       "verified",
				"diff":         false,
				"diffs":        []any{},
				"diff_count":   0,
				"notes":        "macOS 稍后读全部未读并排核对：图标、行高与留白一致，无差异。",
				"pair_image":   "pairs/mac-rl-all-pair.png",
				"design_image": "screenshots/mac-rl-all.png",
			},
			map[string]any{
				"id":           "mac-toast",
				"platform":     "macOS",
				"is_motion":    true,
				"status":       "verified_live_pair",
				"diff":         false,
				"diffs":        []any{},
				"diff_count":   0,
				"notes":        "macOS 动效 0%/50%/100% 三帧与 Reduce Motion 对照一致，无差异。",
				"pair_image":   "pairs/mac-toast-pair.png",
				"design_image": "screenshots/mac-toast.png",
				"motion": map[string]any{
					"recording": "motion/mac-toast.mov",
					"frames": map[string]any{
						"0":   "motion/mac-toast-00.png",
						"50":  "motion/mac-toast-50.png",
						"100": "motion/mac-toast-100.png",
					},
					"reduce_motion": "motion/mac-toast-rm.png",
				},
			},
		},
	}
	f.writeDocs()
	return f
}

func (f *parityFixture) writeDocs() {
	f.t.Helper()
	for path, doc := range map[string]any{
		f.manifestPath:  f.manifest,
		f.checklistPath: f.checklist,
		f.matrixPath:    f.matrix,
	} {
		data, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *parityFixture) row(id string) map[string]any {
	f.t.Helper()
	for _, raw := range f.matrix["rows"].([]any) {
		row := raw.(map[string]any)
		if row["id"] == id {
			return row
		}
	}
	f.t.Fatalf("fixture row %q not found", id)
	return nil
}

func (f *parityFixture) manifestItem(id string) map[string]any {
	f.t.Helper()
	for _, raw := range f.manifest["items"].([]any) {
		item := raw.(map[string]any)
		if item["id"] == id {
			return item
		}
	}
	f.t.Fatalf("fixture manifest item %q not found", id)
	return nil
}

func (f *parityFixture) run(args ...string) (int, string) {
	f.t.Helper()
	base := []string{
		parityScriptPath(f.t),
		"--manifest", f.manifestPath,
		"--checklist", f.checklistPath,
	}
	if len(args) == 0 {
		args = []string{"--matrix", f.matrixPath}
	}
	cmd := exec.Command("python3", append(base, args...)...)
	output, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			f.t.Fatalf("run validator: %v\n%s", err, output)
		}
		code = exitErr.ExitCode()
	}
	return code, string(output)
}

func TestParityEvidenceGateAcceptsCompleteRound(t *testing.T) {
	f := newParityFixture(t)
	code, out := f.run()
	if code != 0 {
		t.Fatalf("complete fixture rejected:\n%s", out)
	}
	for _, want := range []string{"OK:", "manifest 3 items", "matrix 2 rows", "2 pairs", "1 motion rows"} {
		if !strings.Contains(out, want) {
			t.Fatalf("validator output missing %q: %s", want, out)
		}
	}
	if code, out := f.run("--manifest-only"); code != 0 {
		t.Fatalf("manifest-only validation failed:\n%s", out)
	}
}

func TestParityEvidenceGateRejectsEachViolation(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(f *parityFixture)
		contains []string
	}{
		{
			name: "missing matrix row coverage",
			mutate: func(f *parityFixture) {
				f.matrix["rows"] = f.matrix["rows"].([]any)[1:]
			},
			contains: []string{"coverage", "mac-rl-all", "no matrix row"},
		},
		{
			name: "difference status",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["status"] = "差异"
			},
			contains: []string{"mac-rl-all", "status", "not verified/consistent"},
		},
		{
			name: "blocked row",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["blocked"] = true
			},
			contains: []string{"mac-rl-all", "blocked is true"},
		},
		{
			name: "row follow-up",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["follow_up"] = "YOR-999"
			},
			contains: []string{"mac-rl-all", "follow_up"},
		},
		{
			name: "matrix follow-up list",
			mutate: func(f *parityFixture) {
				f.matrix["open_followups"] = []any{"YOR-999"}
			},
			contains: []string{"open_followups"},
		},
		{
			name: "duplicate pair MD5",
			mutate: func(f *parityFixture) {
				// Overwrite the second pair with the first row's pair bytes so
				// two rows share one side-by-side image.
				data, err := os.ReadFile(filepath.Join(f.dir, "pairs", "mac-rl-all-pair.png"))
				if err != nil {
					f.t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(f.dir, "pairs", "mac-toast-pair.png"), data, 0o644); err != nil {
					f.t.Fatal(err)
				}
			},
			contains: []string{"duplicate pair image MD5", "mac-rl-all", "mac-toast"},
		},
		{
			name: "missing pair file",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["pair_image"] = "pairs/not-there.png"
			},
			contains: []string{"mac-rl-all", "pair image not found"},
		},
		{
			name: "pair is a single screenshot",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["pair_image"] = "screenshots/mac-rl-all.png"
			},
			contains: []string{"mac-rl-all", "identical to its design screenshot"},
		},
		{
			name: "missing motion frame",
			mutate: func(f *parityFixture) {
				frames := f.row("mac-toast")["motion"].(map[string]any)["frames"].(map[string]any)
				delete(frames, "50")
			},
			contains: []string{"mac-toast", "missing motion frame 50%"},
		},
		{
			name: "identical motion frames",
			mutate: func(f *parityFixture) {
				frames := f.row("mac-toast")["motion"].(map[string]any)["frames"].(map[string]any)
				frames["50"] = "motion/mac-toast-00.png"
				frames["100"] = "motion/mac-toast-00.png"
			},
			contains: []string{"mac-toast", "identical"},
		},
		{
			name: "missing motion recording",
			mutate: func(f *parityFixture) {
				f.row("mac-toast")["motion"].(map[string]any)["recording"] = "motion/missing.mov"
			},
			contains: []string{"mac-toast", "motion recording not found"},
		},
		{
			name: "missing Reduce Motion evidence",
			mutate: func(f *parityFixture) {
				delete(f.row("mac-toast")["motion"].(map[string]any), "reduce_motion")
			},
			contains: []string{"mac-toast", "missing Reduce Motion evidence"},
		},
		{
			name: "manifest missing checklist item",
			mutate: func(f *parityFixture) {
				items := f.manifest["items"].([]any)
				f.manifest["items"] = items[:2]
			},
			contains: []string{"missing checklist item", "and-motion-slowmo-035x"},
		},
		{
			name: "manifest duplicate screenshot MD5",
			mutate: func(f *parityFixture) {
				src := filepath.Join(f.dir, "screenshots", "mac-toast.png")
				dst := filepath.Join(f.dir, "screenshots", "mac-rl-all.png")
				data, err := os.ReadFile(src)
				if err != nil {
					f.t.Fatal(err)
				}
				if err := os.WriteFile(dst, data, 0o644); err != nil {
					f.t.Fatal(err)
				}
				digest, size := fileMD5AndSize(f.t, dst)
				item := f.manifestItem("mac-rl-all")
				item["md5"] = digest
				item["bytes"] = size
			},
			contains: []string{"duplicate rendered screenshot MD5", "mac-rl-all", "mac-toast"},
		},
		{
			name: "manifest dimension mismatch",
			mutate: func(f *parityFixture) {
				f.manifestItem("mac-rl-all")["width"] = 999
			},
			contains: []string{"mac-rl-all", "width 999"},
		},
		{
			name: "manifest missing screenshot file",
			mutate: func(f *parityFixture) {
				if err := os.Remove(filepath.Join(f.dir, "screenshots", "mac-rl-all.png")); err != nil {
					f.t.Fatal(err)
				}
			},
			contains: []string{"mac-rl-all", "screenshot file not found"},
		},
		{
			name: "manifest totals mismatch",
			mutate: func(f *parityFixture) {
				f.manifest["totals"].(map[string]any)["all"] = 99
			},
			contains: []string{"totals.all"},
		},
		{
			name: "row excluded without manifest exclusion",
			mutate: func(f *parityFixture) {
				f.matrix["rows"] = append(f.matrix["rows"].([]any), map[string]any{
					"id":       "mac-extra",
					"platform": "macOS",
					"status":   "excluded",
				})
			},
			contains: []string{"mac-extra", "not present in the prototype manifest"},
		},
		{
			name: "extra row not in manifest",
			mutate: func(f *parityFixture) {
				rows := f.matrix["rows"].([]any)
				f.matrix["rows"] = append(rows, map[string]any{
					"id":         "mac-unknown",
					"platform":   "macOS",
					"status":     "verified",
					"pair_image": "pairs/mac-rl-all-pair.png",
				})
			},
			contains: []string{"mac-unknown", "not present in the prototype manifest"},
		},
		{
			name: "passing row with diff true",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["diff"] = true
			},
			contains: []string{"mac-rl-all", "diff", "contradictory"},
		},
		{
			name: "passing row with non-empty diffs",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["diffs"] = []any{"图标偏移 1 px"}
			},
			contains: []string{"mac-rl-all", "diffs", "non-empty"},
		},
		{
			name: "passing row with non-empty findings",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["findings"] = []any{"button gap mismatch"}
			},
			contains: []string{"mac-rl-all", "findings", "non-empty"},
		},
		{
			name: "passing row with positive diff_count",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["diff_count"] = 1
			},
			contains: []string{"mac-rl-all", "diff_count", "must be 0"},
		},
		{
			name: "passing row diff_count mismatches diffs length",
			mutate: func(f *parityFixture) {
				row := f.row("mac-rl-all")
				row["diff_count"] = 0
				row["diffs"] = []any{"图标偏移 1 px"}
			},
			contains: []string{"mac-rl-all", "diff_count", "does not match diffs length"},
		},
		{
			name: "passing row contradicting verdict",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["verdict"] = "差异"
			},
			contains: []string{"mac-rl-all", "verdict", "contradicts passing status"},
		},
		{
			name: "passing row missing notes",
			mutate: func(f *parityFixture) {
				delete(f.row("mac-rl-all"), "notes")
			},
			contains: []string{"mac-rl-all", "notes must not be empty"},
		},
		{
			name: "passing row blank notes",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["notes"] = "   "
			},
			contains: []string{"mac-rl-all", "notes must not be empty"},
		},
		{
			name: "all rows reuse identical template notes",
			mutate: func(f *parityFixture) {
				template := "已逐项并排核对，无差异。"
				f.row("mac-rl-all")["notes"] = template
				f.row("mac-toast")["notes"] = template
			},
			contains: []string{"reuse identical template notes"},
		},
		{
			name: "matrix level positive diff_count",
			mutate: func(f *parityFixture) {
				f.matrix["diff_count"] = 1
			},
			contains: []string{"matrix", "diff_count", "must be 0"},
		},
		{
			name: "design screenshot file missing",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["design_image"] = "screenshots/not-there.png"
			},
			contains: []string{"mac-rl-all", "design screenshot not found"},
		},
		{
			name: "design screenshot mismatches manifest screenshot",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["design_image"] = "screenshots/mac-toast.png"
			},
			contains: []string{"mac-rl-all", "design screenshot md5", "does not match manifest"},
		},
		{
			name: "actual screenshot file missing",
			mutate: func(f *parityFixture) {
				f.row("mac-rl-all")["actual_image"] = "screenshots/missing-actual.png"
			},
			contains: []string{"mac-rl-all", "actual screenshot not found"},
		},
		{
			name: "checklist counts mismatch",
			mutate: func(f *parityFixture) {
				f.checklist["counts"].(map[string]any)["total"] = 99
			},
			contains: []string{"checklist: counts.total", "99", "computed 3"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newParityFixture(t)
			tc.mutate(f)
			f.writeDocs()
			code, out := f.run()
			if code == 0 {
				t.Fatalf("gate accepted invalid evidence:\n%s", out)
			}
			for _, want := range tc.contains {
				if !strings.Contains(out, want) {
					t.Fatalf("validator output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

func markToastAsGesture(f *parityFixture, gesture string) {
	f.t.Helper()
	for _, raw := range f.checklist["items"].([]any) {
		item := raw.(map[string]any)
		if item["id"] == "mac-toast" {
			item["gesture"] = gesture
		}
	}
	f.manifestItem("mac-toast")["gesture"] = gesture
}

func TestParityEvidenceGateValidatesGestureMotionEvidence(t *testing.T) {
	t.Run("accepts complete gesture evidence", func(t *testing.T) {
		f := newParityFixture(t)
		markToastAsGesture(f, "swipe_left")
		motion := f.row("mac-toast")["motion"].(map[string]any)
		motion["gesture"] = "swipe_left"
		motion["instrumented_test"] = "GestureMotionRegressionTest.videosPagerSwipeLeftAndRightSwitchTabs"
		f.writeDocs()
		if code, out := f.run(); code != 0 {
			t.Fatalf("complete gesture fixture rejected:\n%s", out)
		}
	})

	cases := []struct {
		name     string
		mutate   func(f *parityFixture)
		contains []string
	}{
		{
			name: "missing gesture evidence",
			mutate: func(f *parityFixture) {
				motion := f.row("mac-toast")["motion"].(map[string]any)
				motion["instrumented_test"] = "GestureMotionRegressionTest.example"
			},
			contains: []string{"mac-toast", "missing gesture evidence"},
		},
		{
			name: "gesture evidence mismatch",
			mutate: func(f *parityFixture) {
				motion := f.row("mac-toast")["motion"].(map[string]any)
				motion["gesture"] = "double_click"
				motion["instrumented_test"] = "GestureMotionRegressionTest.example"
			},
			contains: []string{"mac-toast", "does not match checklist gesture", "double_click", "swipe_left"},
		},
		{
			name: "missing instrumented test reference",
			mutate: func(f *parityFixture) {
				motion := f.row("mac-toast")["motion"].(map[string]any)
				motion["gesture"] = "swipe_left"
			},
			contains: []string{"mac-toast", "missing instrumented_test reference"},
		},
		{
			name: "unknown checklist gesture",
			mutate: func(f *parityFixture) {
				markToastAsGesture(f, "pinch")
				motion := f.row("mac-toast")["motion"].(map[string]any)
				motion["gesture"] = "pinch"
				motion["instrumented_test"] = "GestureMotionRegressionTest.example"
			},
			contains: []string{"mac-toast", "unknown gesture", "pinch"},
		},
		{
			name: "manifest gesture mismatch",
			mutate: func(f *parityFixture) {
				markToastAsGesture(f, "swipe_left")
				f.manifestItem("mac-toast")["gesture"] = "swipe_up"
				motion := f.row("mac-toast")["motion"].(map[string]any)
				motion["gesture"] = "swipe_left"
				motion["instrumented_test"] = "GestureMotionRegressionTest.example"
			},
			contains: []string{"mac-toast", "gesture=", "checklist says"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newParityFixture(t)
			if tc.name != "unknown checklist gesture" {
				markToastAsGesture(f, "swipe_left")
			}
			tc.mutate(f)
			f.writeDocs()
			code, out := f.run()
			if code == 0 {
				t.Fatalf("gate accepted invalid gesture evidence:\n%s", out)
			}
			for _, want := range tc.contains {
				if !strings.Contains(out, want) {
					t.Fatalf("validator output missing %q:\n%s", want, out)
				}
			}
		})
	}
}
