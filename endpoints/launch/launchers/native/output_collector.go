package native

import (
	"bytes"
	"io"
	"slices"
	"sync"
)

const maxOutputLineBytes = 64 << 10

type outputCollector struct {
	mu       sync.Mutex
	maxLines int
	lines    []string
	partial  []byte
	closed   bool

	// Set before writing. Runs synchronously on the output reader.
	onLine func(string)
}

func newOutputCollector(maxLines int) *outputCollector {
	return &outputCollector{maxLines: maxLines}
}

func (oc *outputCollector) Lines() []string {
	oc.mu.Lock()
	defer oc.mu.Unlock()
	return slices.Clone(oc.lines)
}

func (oc *outputCollector) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		part, rest, newline := bytes.Cut(p, []byte{'\n'})
		oc.mu.Lock()
		if oc.closed {
			oc.mu.Unlock()
			return n - len(p), io.ErrClosedPipe
		}
		keep := min(len(part), maxOutputLineBytes-len(oc.partial))
		oc.partial = append(oc.partial, part[:keep]...)
		if !newline {
			oc.mu.Unlock()
			break
		}
		line := oc.finishLine()
		oc.mu.Unlock()

		if oc.onLine != nil {
			oc.onLine(line)
		}
		p = rest
	}
	return n, nil
}

func (oc *outputCollector) finishLine() string {
	line := string(bytes.TrimSuffix(oc.partial, []byte{'\r'}))
	oc.partial = oc.partial[:0]
	oc.lines = append(oc.lines, line)
	if len(oc.lines) > oc.maxLines {
		oc.lines = oc.lines[1:]
	}
	return line
}

func (oc *outputCollector) Close() error {
	oc.mu.Lock()
	oc.closed = true
	if len(oc.partial) == 0 {
		oc.mu.Unlock()
		return nil
	}
	line := oc.finishLine()
	oc.mu.Unlock()

	if oc.onLine != nil {
		oc.onLine(line)
	}
	return nil
}
