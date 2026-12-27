//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func TestRecordBufferBoundaries(t *testing.T) {
	const maxRecord = 8 << 20
	const last = "partial record, no newline"
	big := strings.Repeat("a", maxRecord-1) + "\n"
	r := bufio.NewReaderSize(io.MultiReader(
		strings.NewReader("ok\n"+strings.Repeat("c", 31)+"\n"),
		strings.NewReader(big), strings.NewReader("!"), strings.NewReader(big),
		strings.NewReader("next\n"+last),
	), 128<<10)
	var scan recordBuffer
	for i, want := range []string{"ok\n", strings.Repeat("c", 31) + "\n", big, "", "next\n", last} {
		got, n, err := scan.read(r)
		expected := int64(len(want))
		if want == "" {
			expected = maxRecord + 1
		}
		var end error
		if want == last {
			end = io.EOF
		}
		if n != expected || string(got) != want || err != end || cap(scan.scratch) > maxRecord {
			t.Fatalf("record %d, got %d bytes, advanced %d, error %v, capacity %d", i, len(got), n, err, cap(scan.scratch))
		}
	}
}

func TestRecordBufferReusesLongLinesWithinOneScan(t *testing.T) {
	const size = 256 << 10
	input := strings.Repeat("x", size-1) + "\n"
	src := strings.NewReader(input)
	r := bufio.NewReaderSize(src, 64<<10)
	var scan recordBuffer
	n := testing.AllocsPerRun(20, func() {
		src.Reset(input)
		r.Reset(src)
		b, n, err := scan.read(r)
		if n != size || len(b) != size || err != nil || b[size-1] != '\n' {
			t.Fatal(n, len(b), err)
		}
	})
	if n > 0 {
		t.Fatalf("allocated %.1f times per continued record", n)
	}
}
