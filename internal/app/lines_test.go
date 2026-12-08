package app

import (
	"context"
	"strings"
	"testing"
)

func ptrInt(n int) *int { return &n }

func eqInt(a, b *int) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func TestReadLines(t *testing.T) {
	cases := []struct {
		name         string
		data         string
		start, count int
		maxBytes     int64
		content      string
		end          int
		next, total  *int
	}{
		{"middle window", "1\n2\n3\n4\n", 2, 2, 0, "2\n3\n", 3, ptrInt(4), nil},
		{"window reaching the end", "1\n2\n3\n", 2, 2, 0, "2\n3\n", 3, nil, ptrInt(3)},
		{"window past the end", "1\n2\n3\n", 3, 5, 0, "3\n", 3, nil, ptrInt(3)},
		{"last line without newline", "a\nb", 2, 1, 0, "b", 2, nil, ptrInt(2)},
		{"whole lines within max_bytes", "aa\nbb\ncc\n", 1, 0, 7, "aa\nbb\n", 2, ptrInt(3), nil},
		{"long line before the window", strings.Repeat("x", 10000) + "\nend\n", 2, 1, 0, "end\n", 2, nil, ptrInt(2)},
		{"CRLF kept verbatim", "a\r\nb\r\n", 1, 1, 0, "a\r\n", 1, ptrInt(2), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := workspace(&fakeGateway{data: tc.data}, "ro", "")
			r, err := w.ReadLines(context.Background(), "f.txt", tc.start, tc.count, tc.maxBytes)
			if err != nil {
				t.Fatal(err)
			}
			if r.Content != tc.content || r.StartLine != tc.start || r.EndLine != tc.end || !eqInt(r.NextLine, tc.next) || !eqInt(r.TotalLines, tc.total) {
				t.Fatalf("ReadLines = %+v (next %v, total %v)", r, r.NextLine, r.TotalLines)
			}
			if r.BytesReturned != len(tc.content) || r.Truncated != (tc.next != nil) || len(r.LineEnds) != tc.end-tc.start+1 {
				t.Fatalf("bookkeeping = %+v", r)
			}
		})
	}
}

func TestReadLinesRefusals(t *testing.T) {
	cases := []struct {
		name, data   string
		start, count int
		maxBytes     int64
		want         string
	}{
		{"past the end", "1\n2\n", 3, 1, 0, "start_line 3 is past the end of the file, which has 2 lines"},
		{"empty file", "", 1, 1, 0, "past the end of the file, which has 0 lines"},
		{"line longer than max_bytes", "short\n" + strings.Repeat("x", 20) + "\n", 2, 1, 10, "line 2 is longer than max_bytes"},
		{"long line in the window", "a\n" + strings.Repeat("y", 9000) + "\n", 2, 1, 0, "line 2 is longer than max_bytes"},
		{"binary", "a\x00b\n", 1, 1, 0, "not UTF-8 text"},
		{"invalid start", "a\n", 0, 1, 0, "start_line must be"},
		{"invalid count", "a\n", 1, 10001, 0, "line_count must be"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := workspace(&fakeGateway{data: tc.data}, "ro", "")
			_, err := w.ReadLines(context.Background(), "f.txt", tc.start, tc.count, tc.maxBytes)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ReadLines error = %v; want %q", err, tc.want)
			}
		})
	}
}
