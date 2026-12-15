package native

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOutputCollectorLongLine(t *testing.T) {
	oc := newOutputCollector(2)
	chunk := strings.Repeat("x", 32<<10)
	for range 64 {
		n, err := io.WriteString(oc, chunk)
		require.NoError(t, err)
		require.Equal(t, len(chunk), n)
	}
	_, err := io.WriteString(oc, "\nnext line\n")
	require.NoError(t, err)
	require.Equal(t, []string{strings.Repeat("x", 64<<10), "next line"}, oc.Lines())
}

func TestOutputCollectorLines(t *testing.T) {
	oc := newOutputCollector(3)
	var seen []string
	oc.onLine = func(line string) {
		seen = append(seen, line)
	}

	for _, chunk := range []string{"fi", "rst\r", "\n\nsecond\nthi", "rd"} {
		_, err := io.WriteString(oc, chunk)
		require.NoError(t, err)
	}
	snapshot := oc.Lines()
	require.Equal(t, []string{"first", "", "second"}, snapshot)
	snapshot[1] = "changed"

	require.NoError(t, oc.Close())
	require.NoError(t, oc.Close())
	require.Equal(t, []string{"", "second", "third"}, oc.Lines())
	require.Equal(t, []string{"first", "", "second", "third"}, seen)
	_, err := io.WriteString(oc, "late")
	require.ErrorIs(t, err, io.ErrClosedPipe)
}

func TestOutputCollectorConcurrentSnapshots(t *testing.T) {
	oc := newOutputCollector(4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			io.WriteString(oc, "line\n")
		}
	}()
	for range 1000 {
		require.LessOrEqual(t, len(oc.Lines()), 4)
	}
	<-done
	require.Equal(t, []string{"line", "line", "line", "line"}, oc.Lines())
}
