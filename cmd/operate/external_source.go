package operate

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/headway/state"
	"github.com/itchio/httpkit/eos"
	"github.com/itchio/httpkit/htfs"
	"github.com/pkg/errors"
)

// file types we install from an external upload. the URL is whatever the
// developer typed in and most of them are webpages
type externalFormat struct {
	exts   []string
	offset int
	magic  []byte
}

var externalFormats = []externalFormat{
	{exts: []string{".zip"}, magic: []byte("PK\x03\x04")},
	{exts: []string{".7z"}, magic: []byte("7z\xbc\xaf\x27\x1c")},
	{exts: []string{".rar"}, magic: []byte("Rar!\x1a\x07")},
	{exts: []string{".gz", ".tgz"}, magic: []byte("\x1f\x8b")},
	{exts: []string{".bz2", ".tbz2"}, magic: []byte("BZh")},
	{exts: []string{".xz", ".txz"}, magic: []byte("\xfd7zXZ\x00")},
	{exts: []string{".tar"}, offset: 257, magic: []byte("ustar")},
	{exts: []string{".exe"}, magic: []byte("MZ")},
}

// enough to reach the tar magic
const externalSniffSize = 512

// CheckExternalSource returns CodeUnsupportedHost unless file has a known
// size, a name with a supported extension, and contents that match it.
func CheckExternalSource(consumer *state.Consumer, host string, file eos.File) error {
	stat, err := file.Stat()
	if err != nil {
		return errors.WithStack(err)
	}

	reject := func(reason string) error {
		consumer.Warnf("External upload from (%s) can't be installed: %s", host, reason)
		return errors.WithStack(butlerd.CodeUnsupportedHost)
	}

	if stat.Size() <= 0 {
		return reject("server did not send a file size")
	}

	name := strings.ToLower(stat.Name())
	var format *externalFormat
	for i, f := range externalFormats {
		for _, ext := range f.exts {
			if strings.HasSuffix(name, ext) {
				format = &externalFormats[i]
			}
		}
	}
	if format == nil {
		return reject("(" + stat.Name() + ") is not a supported file type")
	}

	buf := make([]byte, externalSniffSize)
	n, err := io.ReadFull(io.NewSectionReader(file, 0, externalSniffSize), buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return errors.WithStack(err)
	}
	buf = buf[:n]

	end := format.offset + len(format.magic)
	if len(buf) < end || !bytes.Equal(buf[format.offset:end], format.magic) {
		return reject("contents of (" + stat.Name() + ") don't match its extension")
	}

	return nil
}

// ExternalOpenError returns CodeUnsupportedHost when the server refused the
// request. Should only be used with an error from opening an external upload
func ExternalOpenError(consumer *state.Consumer, host string, err error) error {
	if isUploadGone(err) {
		return &butlerd.CodedError{Code: butlerd.CodeInstallUploadGone, Err: err}
	}

	cause := errors.Cause(err)

	// itchfs renews the URL on a 400 or 403 until it gives up
	refused := cause == htfs.ErrNotFound || cause == htfs.ErrTooManyRenewals
	if se, ok := cause.(*htfs.ServerError); ok {
		refused = se.StatusCode >= 400 && se.StatusCode < 500 && se.StatusCode != http.StatusTooManyRequests
	}

	if refused {
		consumer.Warnf("External upload from (%s) can't be installed: %v", host, cause)
		return errors.WithStack(butlerd.CodeUnsupportedHost)
	}
	return err
}
