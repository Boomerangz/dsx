package httpapi

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/igorzygin/dsx/internal/domain"
)

func TestReplayDropsDeltasALaterItemUpdateReplaces(t *testing.T) {
	upd := func(seq domain.Seq, id domain.ItemID) domain.Event {
		return domain.Event{Seq: seq, Type: domain.EventItemUpdated, Item: &domain.Item{ID: id}}
	}
	delta := func(seq domain.Seq, id domain.ItemID) domain.Event {
		return domain.Event{Seq: seq, Type: domain.EventTextDelta, Delta: &domain.Delta{ItemID: id, Text: "x"}}
	}
	got := replay([]domain.Event{
		upd(1, "a"), delta(2, "a"), delta(3, "b"), delta(4, "a"), upd(5, "a"), delta(6, "a"),
	})
	var seqs []domain.Seq
	for _, ev := range got {
		seqs = append(seqs, ev.Seq)
	}
	// 2 and 4 fold into a and are replaced by 5; 3 has no later update; 6 streams after it.
	if len(seqs) != 4 || seqs[0] != 1 || seqs[1] != 3 || seqs[2] != 5 || seqs[3] != 6 {
		t.Fatalf("replayed seqs = %v", seqs)
	}
}

func TestReplayCollapsesConsecutiveItemUpdatesAndCompactsLegacyDiffs(t *testing.T) {
	lines := make([]string, 1000)
	for i := range lines {
		lines[i] = fmt.Sprintf("const x%d = %d", i+1, i+1)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "@@ -1,%d +1,%d @@\n", len(lines), len(lines))
	for _, l := range lines {
		b.WriteByte('-')
		b.WriteString(l)
		b.WriteByte('\n')
	}
	for i, l := range lines {
		b.WriteByte('+')
		if i == 5 || i == 900 {
			b.WriteString(l + " // edited")
		} else {
			b.WriteString(l)
		}
		b.WriteByte('\n')
	}
	legacy := strings.TrimSuffix(b.String(), "\n")
	origItem := &domain.Item{ID: "e1", Kind: domain.ItemFileChange, Diff: legacy}
	got := replay([]domain.Event{
		{Seq: 1, Type: domain.EventItemUpdated, Item: &domain.Item{ID: "e1", Kind: domain.ItemFileChange, Status: domain.ItemStreaming}},
		{Seq: 2, Type: domain.EventItemUpdated, Item: origItem},
	})
	if len(got) != 1 || got[0].Seq != 2 {
		t.Fatalf("expected consecutive updates collapsed to seq 2, got %+v", got)
	}
	if len(got[0].Item.Diff) >= 1000 {
		t.Fatalf("expected legacy diff compacted (<1000B), got %dB", len(got[0].Item.Diff))
	}
	if origItem.Diff != legacy {
		t.Fatal("replay must not mutate the source item")
	}
}

func TestReplayTruncatesLargeCommandAndToolOutputsUTF8Safely(t *testing.T) {
	// Multi-byte Cyrillic runes force truncation to step back to a rune boundary.
	huge := strings.Repeat("ж", (maxReplayedOutputBytes/2)+100)
	cmdItem := &domain.Item{ID: "c1", Kind: domain.ItemCommand, Text: huge}
	toolItem := &domain.Item{ID: "t1", Kind: domain.ItemToolCall, Text: huge}
	msgItem := &domain.Item{ID: "m1", Kind: domain.ItemAssistantMessage, Text: huge}
	userItem := &domain.Item{ID: "u1", Kind: domain.ItemUserMessage, Text: huge}

	got := replay([]domain.Event{
		{Seq: 1, Type: domain.EventItemUpdated, Item: cmdItem},
		{Seq: 2, Type: domain.EventItemUpdated, Item: toolItem},
		{Seq: 3, Type: domain.EventItemUpdated, Item: msgItem},
		{Seq: 4, Type: domain.EventItemUpdated, Item: userItem},
	})
	for _, idx := range []int{0, 1} {
		text := got[idx].Item.Text
		if !utf8.ValidString(text) {
			t.Fatalf("seq %d produced invalid UTF-8", got[idx].Seq)
		}
		if !strings.HasSuffix(text, truncatedMarker) {
			t.Fatalf("seq %d missing truncation marker", got[idx].Seq)
		}
		if len(text) > maxReplayedOutputBytes+len(truncatedMarker) {
			t.Fatalf("seq %d too large: %d", got[idx].Seq, len(text))
		}
	}
	if got[2].Item.Text != huge || got[3].Item.Text != huge {
		t.Fatal("messages must not be truncated on replay")
	}
	if cmdItem.Text != huge || toolItem.Text != huge {
		t.Fatal("replay must not mutate source items")
	}
}
