package diffutil

import (
	"fmt"
	"strings"
	"testing"
)

func TestUnifiedHandlesLargeMultiHunkFileCompactly(t *testing.T) {
	oldLines := make([]string, 1600)
	newLines := make([]string, 1600)
	for i := range oldLines {
		line := fmt.Sprintf("const line_%d = %d", i+1, i+1)
		oldLines[i] = line
		newLines[i] = line
	}
	newLines[4] = "const line_5 = 9999"
	newLines[1420] = "const line_1421 = 8888"

	diff := Unified(strings.Join(oldLines, "\n"), strings.Join(newLines, "\n"))
	if strings.Count(diff, "@@ ") != 2 {
		t.Fatalf("expected 2 hunks, got:\n%s", diff)
	}
	if len(diff) > 1000 {
		t.Fatalf("expected compact diff (<1000B), got %dB", len(diff))
	}
	if !strings.Contains(diff, "-const line_5 = 5\n+const line_5 = 9999") {
		t.Fatalf("missing first hunk:\n%s", diff)
	}
	if !strings.Contains(diff, "-const line_1421 = 1421\n+const line_1421 = 8888") {
		t.Fatalf("missing second hunk:\n%s", diff)
	}
}

func TestCompactZeroContextShrinksLegacyFullFileDiff(t *testing.T) {
	lines := make([]string, 1200)
	for i := range lines {
		lines[i] = fmt.Sprintf("line number %d with some payload text", i+1)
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
		if i == 10 || i == 1000 {
			b.WriteString(l + " CHANGED")
		} else {
			b.WriteString(l)
		}
		b.WriteByte('\n')
	}
	legacy := strings.TrimSuffix(b.String(), "\n")
	compact := CompactZeroContext(legacy)
	if len(compact) >= 1000 {
		t.Fatalf("expected compact diff <1000B, got %dB (legacy %dB)", len(compact), len(legacy))
	}
	if strings.Count(compact, "@@ ") != 2 {
		t.Fatalf("expected 2 hunks, got:\n%s", compact)
	}
}

func TestUnifiedEdgeCases(t *testing.T) {
	if got := Unified("same\n", "same\n"); got != "" {
		t.Fatalf("same = %q", got)
	}
	if got := Unified("", "a\nb\n"); !strings.Contains(got, "@@ -0,0 +1,2 @@") {
		t.Fatalf("added = %q", got)
	}
	if got := Unified("a\nb\n", ""); !strings.Contains(got, "@@ -1,2 +0,0 @@") {
		t.Fatalf("removed = %q", got)
	}
	// Diffs with context lines must be left untouched.
	withCtx := "@@ -1,10 +1,10 @@\n ctx\n-a\n+b\n" + strings.Repeat(" ctx\n", 4000)
	if got := CompactZeroContext(withCtx); got != withCtx {
		t.Fatalf("expected context diff unchanged")
	}
}
