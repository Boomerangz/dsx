package httpapi

import (
	"fmt"
	"strings"
	"testing"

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
