package core

import (
	"context"
	"testing"
)

func TestReadLaterHighlightRangesAndMerge(t *testing.T) {
	ranges := NormalizeReadLaterHighlightRanges([]ReadLaterHighlightRange{
		{Block: 1, Start: 5, End: 9},
		{Block: 0, Start: 10, End: 14},
		{Block: 0, Start: 0, End: 4},
		{Block: 0, Start: 4, End: 6}, // overlaps -> merged
		{Block: 0, Start: -1, End: 3},
		{Block: 2, Start: 2, End: 2},
	})
	if len(ranges) != 3 {
		t.Fatalf("ranges = %+v, want three normalized ranges", ranges)
	}
	if ranges[0] != (ReadLaterHighlightRange{Block: 0, Start: 0, End: 6}) ||
		ranges[1] != (ReadLaterHighlightRange{Block: 0, Start: 10, End: 14}) ||
		ranges[2] != (ReadLaterHighlightRange{Block: 1, Start: 5, End: 9}) {
		t.Fatalf("normalized ranges = %+v", ranges)
	}

	a, ok := NewReadLaterHighlight("item-1", []ReadLaterHighlightRange{{Block: 0, Start: 0, End: 4}}, " quote ", "", 100)
	if !ok || a.Color != "yellow" || a.Quote != "quote" || a.ID == "" {
		t.Fatalf("new highlight = %+v ok=%v", a, ok)
	}
	same, _ := NewReadLaterHighlight("item-1", []ReadLaterHighlightRange{{Block: 0, Start: 0, End: 4}}, "other quote", "green", 200)
	if same.ID != a.ID {
		t.Fatalf("same selection produced a different id: %s vs %s", same.ID, a.ID)
	}

	merged := MergeReadLaterSync(
		ReadLaterSyncState{Highlights: map[string]ReadLaterHighlight{a.ID: a}},
		ReadLaterSyncState{Highlights: map[string]ReadLaterHighlight{same.ID: same}}, // newer quote/color
		ReadLaterSyncState{Highlights: map[string]ReadLaterHighlight{a.ID: a.ApplyDelete(300)}},
	)
	if got := merged.Highlights[a.ID]; !got.Deleted || got.UpdatedAt != 300 {
		t.Fatalf("merged highlight = %+v, want deleted tombstone at 300", got)
	}
	// A stale live peer copy must not resurrect the tombstone.
	merged2 := MergeReadLaterSync(
		ReadLaterSyncState{Highlights: map[string]ReadLaterHighlight{a.ID: a.ApplyDelete(300)}},
		ReadLaterSyncState{Highlights: map[string]ReadLaterHighlight{a.ID: same}},
	)
	if got := merged2.Highlights[a.ID]; !got.Deleted {
		t.Fatalf("stale peer revived tombstone: %+v", got)
	}
}

func TestReadLaterHighlightStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	item := ReadLaterItem{ID: "rl-1", URL: "https://example.com/a", Source: ReadLaterSourceManual, CreatedAt: 1, UpdatedAt: 1}
	if err := store.SaveReadLaterItem(ctx, item); err != nil {
		t.Fatal(err)
	}
	h, _ := NewReadLaterHighlight(item.ID, []ReadLaterHighlightRange{{Block: 0, Start: 0, End: 5}}, "hello", "", 100)
	if err := store.SaveReadLaterHighlight(ctx, h); err != nil {
		t.Fatal(err)
	}
	list, err := store.ListReadLaterHighlights(ctx, item.ID)
	if err != nil || len(list) != 1 || list[0].ID != h.ID {
		t.Fatalf("list = %+v err=%v", list, err)
	}

	// Delete writes a tombstone excluded from live lists.
	del, err := store.DeleteReadLaterHighlight(ctx, h.ID, 200)
	if err != nil || del == nil || !del.Deleted {
		t.Fatalf("delete = %+v err=%v", del, err)
	}
	list, _ = store.ListReadLaterHighlights(ctx, item.ID)
	if len(list) != 0 {
		t.Fatalf("deleted highlight still listed: %+v", list)
	}
	tomb, _ := store.ListReadLaterHighlightTombstones(ctx, item.ID)
	if len(tomb) != 1 || tomb[0].ID != h.ID {
		t.Fatalf("tombstones = %+v", tomb)
	}

	// A stale peer batch cannot revive the tombstone.
	if err := store.SaveReadLaterHighlights(ctx, []ReadLaterHighlight{{ID: h.ID, ItemID: h.ItemID, Ranges: h.Ranges, Quote: h.Quote, Color: h.Color, CreatedAt: h.CreatedAt, UpdatedAt: 150}}); err != nil {
		t.Fatal(err)
	}
	list, _ = store.ListReadLaterHighlights(ctx, item.ID)
	if len(list) != 0 {
		t.Fatalf("stale peer copy revived deleted highlight: %+v", list)
	}

	// A fresh local user save revives the same highlight.
	revived := h
	revived.UpdatedAt = 300
	revived.CreatedAt = 100
	if err := store.SaveReadLaterHighlight(ctx, revived); err != nil {
		t.Fatal(err)
	}
	list, _ = store.ListReadLaterHighlights(ctx, item.ID)
	if len(list) != 1 || list[0].Deleted || list[0].UpdatedAt != 300 {
		t.Fatalf("revived highlight = %+v", list)
	}

	// Deleting the saved page tombstones its highlights.
	ts, err := store.DeleteReadLaterHighlightsForItem(ctx, item.ID, 400)
	if err != nil || len(ts) != 1 || !ts[0].Deleted {
		t.Fatalf("item delete tombstones = %+v err=%v", ts, err)
	}
	if _, err := store.GetReadLaterHighlight(ctx, h.ID); err != nil {
		t.Fatal(err)
	}
}
