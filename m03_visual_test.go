package main

import (
	"testing"
	"time"

	mui "github.com/simon/youtube-reader/ui"
)

func TestVideoCardStroke(t *testing.T) {
	tokens := mui.NewTokens(nil, false)

	if got := videoCardStroke(tokens, true, false); got != tokens.Accent {
		t.Fatalf("selected card stroke = %v, want Accent %v", got, tokens.Accent)
	}
	if got := videoCardStroke(tokens, true, true); got != tokens.Accent {
		t.Fatalf("selected+hovered card stroke = %v, want Accent %v", got, tokens.Accent)
	}
	if got := videoCardStroke(tokens, false, true); got != tokens.Border {
		t.Fatalf("hovered card stroke = %v, want Border %v", got, tokens.Border)
	}
	if got := videoCardStroke(tokens, false, false); got != tokens.BorderSoft {
		t.Fatalf("rest card stroke = %v, want BorderSoft %v", got, tokens.BorderSoft)
	}
}

func TestVideoCardEntranceOffsetY(t *testing.T) {
	if got := videoCardEntranceOffsetY(0, 0); got != 8 {
		t.Fatalf("t=0 idx=0 offset = %v, want 8", got)
	}
	if got := videoCardEntranceOffsetY(50*time.Millisecond, 10); got != 8 {
		t.Fatalf("staggered idx=10 offset = %v, want 8", got)
	}
	if got := videoCardEntranceOffsetY(500*time.Millisecond, 0); got != 0 {
		t.Fatalf("settled offset = %v, want 0", got)
	}
	mid := videoCardEntranceOffsetY(100*time.Millisecond, 0)
	if mid <= 0 || mid >= 8 {
		t.Fatalf("mid offset = %v, want in (0, 8)", mid)
	}
}

func TestVideoCardTitleWeight(t *testing.T) {
	if got := videoCardTitleWeight(false); got != 600 {
		t.Fatalf("unread weight = %d, want 600", got)
	}
	if got := videoCardTitleWeight(true); got != 400 {
		t.Fatalf("read weight = %d, want 400", got)
	}
}

func TestWereadHmPopScale(t *testing.T) {
	if got := wereadHmPopScale(0, 0); got != 0.76 {
		t.Fatalf("t=0 week=0 scale = %v, want 0.76", got)
	}
	if got := wereadHmPopScale(5*time.Millisecond, 2); got != 0.76 {
		t.Fatalf("staggered start scale = %v, want 0.76", got)
	}
	if got := wereadHmPopScale(300*time.Millisecond, 0); got != 1.0 {
		t.Fatalf("settled scale = %v, want 1.0", got)
	}
	mid := wereadHmPopScale(110*time.Millisecond, 0)
	if mid <= 0.76 || mid >= 1.0 {
		t.Fatalf("mid scale = %v, want in (0.76, 1.0)", mid)
	}
}

func TestWorkspaceAnimElapsedProgression(t *testing.T) {
	w := &Window{}
	t0 := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

	if got := w.workspaceAnimElapsed(WorkspaceVideos, "k1", t0); got != 0 {
		t.Fatalf("initial elapsed = %v, want 0", got)
	}
	if got := w.workspaceAnimElapsed(WorkspaceVideos, "k1", t0.Add(120*time.Millisecond)); got != 120*time.Millisecond {
		t.Fatalf("progressed elapsed = %v, want 120ms", got)
	}
	// Changing key restarts the animation clock.
	if got := w.workspaceAnimElapsed(WorkspaceVideos, "k2", t0.Add(200*time.Millisecond)); got != 0 {
		t.Fatalf("restarted elapsed = %v, want 0", got)
	}
	// Total durations match prototype bounds.
	if got := videoCardAnimTotal(10); got != 460*time.Millisecond {
		t.Fatalf("videoCardAnimTotal(10) = %v, want 460ms", got)
	}
	if got := wereadHmPopTotal(13); got != 316*time.Millisecond {
		t.Fatalf("wereadHmPopTotal(13) = %v, want 316ms", got)
	}
}
