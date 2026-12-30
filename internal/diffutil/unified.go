package diffutil

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type diffOp struct {
	kind byte
	text string
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// Unified computes a line-level unified diff with 3 context lines per hunk.
// It trims common prefix/suffix lines and uses Myers O((N+M)D) on the middle
// slice so sparse edits in large files stay compact and fast.
func Unified(oldText, newText string) string {
	if oldText == newText {
		return ""
	}
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)
	if len(oldLines) == 0 && len(newLines) == 0 {
		return ""
	}

	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}
	oldEnd, newEnd := len(oldLines), len(newLines)
	for oldEnd > prefix && newEnd > prefix && oldLines[oldEnd-1] == newLines[newEnd-1] {
		oldEnd--
		newEnd--
	}

	ops := make([]diffOp, 0, len(oldLines)+len(newLines)-prefix-(len(oldLines)-oldEnd))
	for i := 0; i < prefix; i++ {
		ops = append(ops, diffOp{' ', oldLines[i]})
	}
	ops = append(ops, myersDiff(oldLines[prefix:oldEnd], newLines[prefix:newEnd])...)
	for i := oldEnd; i < len(oldLines); i++ {
		ops = append(ops, diffOp{' ', oldLines[i]})
	}

	return formatHunks(ops, 3)
}

const maxMyersD = 512

func myersDiff(a, b []string) []diffOp {
	n, m := len(a), len(b)
	if n == 0 {
		ops := make([]diffOp, m)
		for i, l := range b {
			ops[i] = diffOp{'+', l}
		}
		return ops
	}
	if m == 0 {
		ops := make([]diffOp, n)
		for i, l := range a {
			ops[i] = diffOp{'-', l}
		}
		return ops
	}

	limit := min(n+m, maxMyersD)
	offset := limit
	v := make([]int, 2*limit+1)
	trace := make([][]int, 0, min(limit+1, 64))

	for d := 0; d <= limit; d++ {
		snap := make([]int, 2*d+1)
		copy(snap, v[offset-d:offset+d+1])
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				return backtrackMyers(trace, a, b, d)
			}
		}
	}

	ops := make([]diffOp, 0, n+m)
	for _, l := range a {
		ops = append(ops, diffOp{'-', l})
	}
	for _, l := range b {
		ops = append(ops, diffOp{'+', l})
	}
	return ops
}

func backtrackMyers(trace [][]int, a, b []string, d int) []diffOp {
	x, y := len(a), len(b)
	ops := make([]diffOp, 0, d+(len(a)+len(b))/2)
	for step := d; step > 0; step-- {
		prev := trace[step]
		k := x - y
		var prevK int
		if k == -step || (k != step && prev[k-1+step] < prev[k+1+step]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := prev[prevK+step]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			ops = append(ops, diffOp{' ', a[x-1]})
			x--
			y--
		}
		if x == prevX {
			ops = append(ops, diffOp{'+', b[y-1]})
			y--
		} else {
			ops = append(ops, diffOp{'-', a[x-1]})
			x--
		}
	}
	for x > 0 && y > 0 {
		ops = append(ops, diffOp{' ', a[x-1]})
		x--
		y--
	}
	slices.Reverse(ops)
	return ops
}

func formatHunks(ops []diffOp, ctxRadius int) string {
	type span struct{ start, end int }
	var changes []int
	for idx, op := range ops {
		if op.kind != ' ' {
			changes = append(changes, idx)
		}
	}
	if len(changes) == 0 {
		return ""
	}
	var hunks []span
	for _, idx := range changes {
		s := max(0, idx-ctxRadius)
		e := min(len(ops), idx+ctxRadius+1)
		if len(hunks) > 0 && s <= hunks[len(hunks)-1].end {
			hunks[len(hunks)-1].end = max(hunks[len(hunks)-1].end, e)
		} else {
			hunks = append(hunks, span{s, e})
		}
	}

	oldPos := make([]int, len(ops)+1)
	newPos := make([]int, len(ops)+1)
	oLine, nLine := 1, 1
	for idx, op := range ops {
		oldPos[idx] = oLine
		newPos[idx] = nLine
		if op.kind != '+' {
			oLine++
		}
		if op.kind != '-' {
			nLine++
		}
	}
	oldPos[len(ops)] = oLine
	newPos[len(ops)] = nLine

	var b strings.Builder
	for _, h := range hunks {
		oCount, nCount := 0, 0
		for _, op := range ops[h.start:h.end] {
			if op.kind != '+' {
				oCount++
			}
			if op.kind != '-' {
				nCount++
			}
		}
		oStart := oldPos[h.start]
		if oCount == 0 {
			oStart = 0
		}
		nStart := newPos[h.start]
		if nCount == 0 {
			nStart = 0
		}
		_, _ = fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oStart, oCount, nStart, nCount)
		for _, op := range ops[h.start:h.end] {
			b.WriteByte(op.kind)
			b.WriteString(op.text)
			b.WriteByte('\n')
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// CompactZeroContext shrinks legacy full-file diffs produced when an earlier
// LCS fallback emitted a single @@ -1,N +1,M @@ hunk with no context lines.
func CompactZeroContext(diff string) string {
	const threshold = 16384
	if len(diff) <= threshold || !strings.HasPrefix(diff, "@@ -1,") {
		return diff
	}
	header, body, ok := strings.Cut(diff, "\n")
	if !ok {
		return diff
	}
	oldCount, newCount, ok := parseFirstHunkHeader(header)
	if !ok {
		return diff
	}
	lines := strings.Split(body, "\n")
	var oldLines, newLines []string
	for _, line := range lines {
		if line == "" {
			continue
		}
		switch line[0] {
		case '-':
			oldLines = append(oldLines, line[1:])
		case '+':
			newLines = append(newLines, line[1:])
		default:
			return diff
		}
	}
	if len(oldLines) != oldCount || len(newLines) != newCount {
		return diff
	}
	compact := Unified(strings.Join(oldLines, "\n"), strings.Join(newLines, "\n"))
	if compact == "" || len(compact) >= len(diff) {
		return diff
	}
	return compact
}

func parseFirstHunkHeader(header string) (int, int, bool) {
	if !strings.HasPrefix(header, "@@ -1,") || !strings.HasSuffix(header, " @@") {
		return 0, 0, false
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(header, "@@ -1,"), " @@")
	oldStr, newPart, ok := strings.Cut(inner, " +1,")
	if !ok {
		return 0, 0, false
	}
	oldCount, err := strconv.Atoi(oldStr)
	if err != nil {
		return 0, 0, false
	}
	newCount, err := strconv.Atoi(newPart)
	if err != nil {
		return 0, 0, false
	}
	return oldCount, newCount, true
}
