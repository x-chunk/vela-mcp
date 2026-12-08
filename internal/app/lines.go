package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"unicode/utf8"

	"go.xchunk.org/vela/api"
)

// MaxLineCount bounds one line window of read_file.
const MaxLineCount = 10000

// LineReadResult is a window of whole lines of a text file. Content is the
// exact bytes of lines StartLine..EndLine, including their line endings, so
// that text copied from it matches the file verbatim. LineEnds holds the end
// offset of every line in Content, for callers that must shorten the window.
type LineReadResult struct {
	Object        *api.Object
	Content       string
	StartLine     int
	EndLine       int
	NextLine      *int
	TotalLines    *int
	BytesReturned int
	Truncated     bool
	LineEnds      []int
}

// ReadLines streams a file and returns up to count whole lines from line
// start (1-based), at most maxBytes of them. Reading stops as soon as the
// window is full, so a window costs the bytes before it rather than the
// whole file; the total line count is therefore known only when the window
// reaches the end. count 0 means as many lines as fit.
func (w *Workspace) ReadLines(ctx context.Context, p string, start, count int, maxBytes int64) (*LineReadResult, error) {
	if start < 1 {
		return nil, invalid("start_line must be 1 or greater")
	}
	if count == 0 {
		count = MaxLineCount
	}
	if count < 1 || count > MaxLineCount {
		return nil, invalid("line_count must be 1..%d", MaxLineCount)
	}
	if maxBytes == 0 {
		maxBytes = w.limits.MaxReadBytes
	}
	if maxBytes < 1 || maxBytes > w.limits.MaxReadBytes {
		return nil, invalid("max_bytes must be 1..%d", w.limits.MaxReadBytes)
	}
	obj, err := w.Stat(ctx, p)
	if err != nil {
		return nil, err
	}
	r, err := w.gateway.Download(ctx, obj.Path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	br := bufio.NewReader(&ctxReader{ctx, r})
	out := &LineReadResult{Object: obj, StartLine: start}
	var content []byte
	for line := 1; ; line++ {
		keep := line >= start
		data, ok, last, tooLong, err := nextLine(br, keep, int(maxBytes)-len(content))
		switch {
		case err != nil:
			return nil, invalid("download interrupted")
		case !ok:
			total := line - 1
			if line <= start {
				return nil, invalid("start_line %d is past the end of the file, which has %d lines", start, total)
			}
			out.TotalLines = &total
			return out.finish(content)
		case !keep:
			continue
		case tooLong:
			if len(content) == 0 {
				return nil, invalid("line %d is longer than max_bytes; download the original file instead", line)
			}
			out.NextLine = &line
			return out.finish(content)
		}
		content = append(content, data...)
		out.EndLine = line
		out.LineEnds = append(out.LineEnds, len(content))
		if last {
			out.TotalLines = &line
			return out.finish(content)
		}
		if line-start+1 == count {
			// A next line exists unless the file ends right here.
			if _, err := br.Peek(1); errors.Is(err, io.EOF) {
				out.TotalLines = &line
			} else {
				next := line + 1
				out.NextLine = &next
			}
			return out.finish(content)
		}
	}
}

// nextLine reads one line including its '\n'. With keep it returns the
// line's bytes, giving up with tooLong as soon as they exceed limit; without
// keep it discards them chunk by chunk, so that skipping a very long line
// never holds it in memory. ok is false when the input ended before the
// line's first byte; last reports a final line without '\n'.
func nextLine(br *bufio.Reader, keep bool, limit int) (line []byte, ok, last, tooLong bool, err error) {
	read := 0
	for {
		chunk, err := br.ReadSlice('\n')
		read += len(chunk)
		if keep {
			if len(line)+len(chunk) > limit {
				return nil, true, false, true, nil
			}
			line = append(line, chunk...)
		}
		switch {
		case err == nil:
			return line, true, false, false, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return line, read > 0, true, false, nil
		default:
			return nil, false, false, false, err
		}
	}
}

func (r *LineReadResult) finish(content []byte) (*LineReadResult, error) {
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return nil, invalid("content is not UTF-8 text; line windows are text only, download the original instead")
	}
	r.Content = string(content)
	r.BytesReturned = len(content)
	r.Truncated = r.NextLine != nil
	return r, nil
}
