package operate_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/cmd/operate"
	"github.com/itchio/headway/state"
	"github.com/itchio/httpkit/eos"
	"github.com/itchio/httpkit/htfs"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_CheckExternalSource(t *testing.T) {
	page := "<!DOCTYPE html><html><body>Download here</body></html>"
	zip := "PK\x03\x04" + strings.Repeat("\x00", 64)
	tar := strings.Repeat("\x00", 257) + "ustar" + strings.Repeat("\x00", 512)

	type response struct {
		body string
		// send the body without a Content-Length
		chunked     bool
		disposition string
	}

	responses := map[string]response{
		"/game.zip":            {body: zip},
		"/Game.ZIP":            {body: zip},
		"/game.tar":            {body: tar},
		"/game.tar.gz":         {body: "\x1f\x8b\x08" + strings.Repeat("\x00", 64)},
		"/setup.exe":           {body: "MZ" + strings.Repeat("\x00", 64)},
		"/download.php":        {body: zip, disposition: `attachment; filename="game.zip"`},
		"/posts/new-build":     {body: page},
		"/file/abc/game.zip":   {body: page},
		"/chunked/game.zip":    {body: zip, chunked: true},
		"/renamed/game.zip":    {body: "Rar!\x1a\x07" + strings.Repeat("\x00", 64)},
		"/game.dmg":            {body: "\x78\xda" + strings.Repeat("\x00", 64)},
		"/game.apk":            {body: zip},
		"/short/game.tar":      {body: "ustar"},
		"/no-extension/game":   {body: zip},
		"/page-as-exe/run.exe": {body: page},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if res.disposition != "" {
			w.Header().Set("Content-Disposition", res.disposition)
		}
		if res.chunked {
			w.(http.Flusher).Flush()
		}
		_, _ = w.Write([]byte(res.body))
	}))
	defer server.Close()

	consumer := &state.Consumer{
		OnMessage: func(lvl string, msg string) {
			t.Logf("[%s] %s", lvl, msg)
		},
	}

	check := func(path string) error {
		file, err := eos.Open(context.Background(), server.URL+path)
		require.NoError(t, err)
		defer file.Close()
		return operate.CheckExternalSource(consumer, "example.org", file)
	}

	_, err := eos.Open(context.Background(), server.URL+"/gone/game.zip")
	require.Error(t, err)
	err = operate.ExternalOpenError(consumer, "example.org", err)
	assert.Equal(t, butlerd.CodeUnsupportedHost, errors.Cause(err))

	for _, refused := range []error{
		&htfs.ServerError{StatusCode: 403},
		errors.WithStack(&htfs.ServerError{StatusCode: 400}),
	} {
		err := operate.ExternalOpenError(consumer, "example.org", refused)
		assert.Equal(t, butlerd.CodeUnsupportedHost, errors.Cause(err))
	}

	for _, passed := range []error{
		errors.New("no route to host"),
		&htfs.ServerError{StatusCode: 503},
		&htfs.ServerError{StatusCode: 429},
		&htfs.ServerError{StatusCode: 200, Code: htfs.ServerErrorCodeNoRangeSupport},
	} {
		assert.Equal(t, passed, operate.ExternalOpenError(consumer, "example.org", passed))
	}

	for _, path := range []string{
		"/game.zip",
		"/Game.ZIP",
		"/game.tar",
		"/game.tar.gz",
		"/setup.exe",
		"/download.php",
	} {
		assert.NoError(t, check(path), path)
	}

	for _, path := range []string{
		"/posts/new-build",
		"/file/abc/game.zip",
		"/chunked/game.zip",
		"/renamed/game.zip",
		"/game.dmg",
		"/game.apk",
		"/short/game.tar",
		"/no-extension/game",
		"/page-as-exe/run.exe",
	} {
		err := check(path)
		assert.Error(t, err, path)
		assert.Equal(t, butlerd.CodeUnsupportedHost, errors.Cause(err), path)
	}
}
