package server_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xMoonrise/gochive/internal/config"
	"github.com/0xMoonrise/gochive/internal/core"
	"github.com/0xMoonrise/gochive/internal/server"
	"github.com/stretchr/testify/require"
)

const pdf = "%PDF-1.4\n" +
	"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
	"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
	"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>\nendobj\n" +
	"trailer\n<< /Size 4 /Root 1 0 R >>\n%%EOF\n"

func newServer(t *testing.T, auth config.AuthConfig) http.Handler {
	t.Helper()
	app := core.NewApp()
	app.Config = &config.Config{
		Mode: config.FS,
		Data: t.TempDir(),
		Auth: auth,
		FS:   config.FSClientConfig{Root: t.TempDir()},
	}
	require.NoError(t, app.Run(core.StageDB, core.StageStorage))
	t.Cleanup(func() { app.Cleanup() })
	return server.NewServer(app)
}

func send(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func form(method, target string, values url.Values) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func upload(t *testing.T, filename, content string) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = part.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func rename(id, filename string) *http.Request {
	return form(http.MethodPatch, "/edit/"+id, url.Values{"filename": {filename}})
}

func TestBasicAuth(t *testing.T) {
	h := newServer(t, config.AuthConfig{Username: "me", Password: "secret"})

	for _, target := range []string{"/", "/get_files/1", "/static/js/index.js"} {
		w := send(h, httptest.NewRequest(http.MethodGet, target, nil))
		require.Equal(t, http.StatusUnauthorized, w.Code, target)
		require.NotEmpty(t, w.Header().Get("WWW-Authenticate"))
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("me", "wrong")
	require.Equal(t, http.StatusUnauthorized, send(h, req).Code)

	req.SetBasicAuth("me", "secret")
	require.Equal(t, http.StatusOK, send(h, req).Code)
}

func TestCrossSiteRequestsAreRejected(t *testing.T) {
	h := newServer(t, config.AuthConfig{})

	req := upload(t, "a.md", "# hi")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	require.Equal(t, http.StatusForbidden, send(h, req).Code)

	req = upload(t, "a.md", "# hi")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	require.Equal(t, http.StatusOK, send(h, req).Code)
}

func TestMarkdownIsNeverServedAsHTML(t *testing.T) {
	h := newServer(t, config.AuthConfig{})
	require.Equal(t, http.StatusOK, send(h, upload(t, "a.md", "<html><script>alert(1)</script>")).Code)

	w := send(h, httptest.NewRequest(http.MethodGet, "/file/1", nil))
	require.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
	require.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
}

func TestRenameCannotChangeTheFileType(t *testing.T) {
	h := newServer(t, config.AuthConfig{})
	require.Equal(t, http.StatusOK, send(h, upload(t, "notes.md", "# hi")).Code)
	require.Equal(t, http.StatusOK, send(h, upload(t, "book.pdf", pdf)).Code)

	require.Equal(t, http.StatusBadRequest, send(h, rename("1", "notes.pdf")).Code)
	require.Equal(t, http.StatusBadRequest, send(h, rename("2", "book.md")).Code)
	require.Equal(t, http.StatusOK, send(h, rename("1", "other.MD")).Code)
	require.Equal(t, http.StatusOK, send(h, rename("2", "other.pdf")).Code)
}

// Older versions allowed renaming a Markdown file to .pdf.
func TestWronglyRenamedFileCanBeFixedAndDeleted(t *testing.T) {
	app := core.NewApp()
	app.Config = &config.Config{Mode: config.FS, Data: t.TempDir(), FS: config.FSClientConfig{Root: t.TempDir()}}
	require.NoError(t, app.Run(core.StageDB, core.StageStorage))
	t.Cleanup(func() { app.Cleanup() })
	h := server.NewServer(app)

	for _, id := range []string{"1", "2"} {
		require.Equal(t, http.StatusOK, send(h, upload(t, id+".md", "# hi")).Code)
	}
	_, err := app.DB.ExecContext(t.Context(), "UPDATE archive SET filename = 'wrong.pdf'")
	require.NoError(t, err)

	require.Equal(t, http.StatusOK, send(h, rename("1", "fixed.md")).Code)
	require.Equal(t, http.StatusOK, send(h, httptest.NewRequest(http.MethodDelete, "/file/2", nil)).Code)
}

func TestUppercaseMarkdownExtension(t *testing.T) {
	h := newServer(t, config.AuthConfig{})
	require.Equal(t, http.StatusOK, send(h, upload(t, "README.MD", "# hi")).Code)
}

func TestEmptyListsAreValidPages(t *testing.T) {
	h := newServer(t, config.AuthConfig{})
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/get_files/1", nil),
		form(http.MethodPost, "/search/1", url.Values{"search": {"nothing"}}),
	} {
		w := send(h, req)
		require.Equal(t, http.StatusOK, w.Code)
		require.JSONEq(t, `{"files":[],"pages":1}`, w.Body.String())
	}
	require.Equal(t, http.StatusNotFound, send(h, httptest.NewRequest(http.MethodGet, "/get_files/2", nil)).Code)
}

func TestUnknownAndInvalidIDs(t *testing.T) {
	h := newServer(t, config.AuthConfig{})
	for id, want := range map[string]int{"999": http.StatusNotFound, "abc": http.StatusBadRequest} {
		favorite := form(http.MethodPost, "/set_favorite/"+id, url.Values{"favorite": {"true"}})
		require.Equal(t, want, send(h, favorite).Code)
		require.Equal(t, want, send(h, rename(id, "a.pdf")).Code)
		require.Equal(t, want, send(h, httptest.NewRequest(http.MethodDelete, "/file/"+id, nil)).Code)
	}
}

func TestFileSupportsRangeRequests(t *testing.T) {
	h := newServer(t, config.AuthConfig{})
	require.Equal(t, http.StatusOK, send(h, upload(t, "a.pdf", pdf)).Code)

	req := httptest.NewRequest(http.MethodGet, "/file/1", nil)
	w := send(h, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "bytes", w.Header().Get("Accept-Ranges"))
	require.Equal(t, pdf, w.Body.String())

	req.Header.Set("Range", "bytes=5-7")
	w = send(h, req)
	require.Equal(t, http.StatusPartialContent, w.Code)
	require.Equal(t, "application/pdf", w.Header().Get("Content-Type"))
	require.Equal(t, pdf[5:8], w.Body.String())

	req.Header.Set("Range", "bytes=999999-")
	require.Equal(t, http.StatusRequestedRangeNotSatisfiable, send(h, req).Code)
}

func TestThumbnailIsNotSentAgainIfUnchanged(t *testing.T) {
	root := t.TempDir()
	app := core.NewApp()
	app.Config = &config.Config{Mode: config.FS, Data: t.TempDir(), FS: config.FSClientConfig{Root: root}}
	require.NoError(t, app.Run(core.StageDB, core.StageStorage))
	t.Cleanup(func() { app.Cleanup() })
	h := server.NewServer(app)
	require.Equal(t, http.StatusOK, send(h, upload(t, "a.pdf", pdf)).Code)

	req := httptest.NewRequest(http.MethodGet, "/images/1", nil)
	w := send(h, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "image/webp", w.Header().Get("Content-Type"))
	require.Equal(t, "private, no-cache", w.Header().Get("Cache-Control"))
	require.NotEmpty(t, w.Body.Bytes())

	req.Header.Set("If-Modified-Since", w.Header().Get("Last-Modified"))
	w = send(h, req)
	require.Equal(t, http.StatusNotModified, w.Code)
	require.Empty(t, w.Body.Bytes())

	// A regenerated thumbnail has a newer date.
	later := time.Now().Add(time.Minute)
	require.NoError(t, os.Chtimes(filepath.Join(root, "images", "1"), later, later))
	require.Equal(t, http.StatusOK, send(h, req).Code)
}
