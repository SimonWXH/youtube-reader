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

func TestWereadHmPopScale(t *testing.T) {
	if got := wereadHmPopScale(0, 0); got != 0.86 {
		t.Fatalf("t=0 week=0 scale = %v, want 0.86", got)
	}
	if got := wereadHmPopScale(5*time.Millisecond, 2); got != 0.86 {
		t.Fatalf("staggered start scale = %v, want 0.86", got)
	}
	if got := wereadHmPopScale(500*time.Millisecond, 0); got != 1.0 {
		t.Fatalf("settled scale = %v, want 1.0", got)
	}
	peak := wereadHmPopScale(169*time.Millisecond, 0)
	if peak <= 1.0 || peak > 1.05 {
		t.Fatalf("peak scale = %v, want in (1.0, 1.05]", peak)
	}
}
