package mansion

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClientTrimsAPIKeyWhitespace(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	ctx := &Context{
		HTTPClient: server.Client(),
		apiAddress: server.URL,
	}

	client := ctx.NewClient(" \tapi-key\r\n")
	assert.Equal(t, "api-key", client.Key)

	res, err := client.Get(context.Background(), client.MakePath("/profile"))
	require.NoError(t, err)
	res.Body.Close()
	assert.Equal(t, "api-key", gotAuth)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// The update check talks to broth, not the API: it must work, and must not
// send any credentials.
func TestQueryLatestVersion(t *testing.T) {
	var gotURL, gotAuth string
	ctx := &Context{
		ContextTimeout: 10,
		HTTPClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotURL = req.URL.String()
			gotAuth = req.Header.Get("Authorization")
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader("v15.24.0\n")),
				Request:    req,
			}, nil
		})},
	}

	res, err := ctx.QueryLatestVersion(VersionVariantStable)
	require.NoError(t, err)
	require.NotNil(t, res.Latest)
	assert.Equal(t, "15.24.0", res.Latest.Name)
	assert.Contains(t, gotURL, "https://broth.itch.zone/butler/")
	assert.Empty(t, gotAuth)
}
