package shell

import (
	"strings"
	"testing"

	"github.com/itchio/headway/state"
)

func TestParserWriterHandlesEverythingBeforeFinishing(t *testing.T) {
	res := &RunSelfResult{}
	w, finish := newParserWriter(&state.Consumer{}, res, nil)

	// a child that fails writes its error last, here without a newline
	lines := []string{
		`{"type":"result","value":{"step":1}}`,
		strings.Repeat("x", 200<<10) + "\r",
		`{"type":"error","message":"install failed"}`,
	}
	if _, err := w.Write([]byte(strings.Join(lines, "\n"))); err != nil {
		t.Fatal(err)
	}
	finish()

	if len(res.Results) != 1 {
		t.Fatalf("expected one result, got %+v", res.Results)
	}
	if len(res.Errors) != 1 || res.Errors[0] != "install failed" {
		t.Fatalf("expected the error, got %+v", res.Errors)
	}
}
