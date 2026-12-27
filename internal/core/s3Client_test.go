package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xMoonrise/gochive/internal/config"
	"github.com/stretchr/testify/require"
)

func s3App(endpoint string) *App {
	return &App{Config: &config.Config{Mode: config.S3, S3: config.S3ClientConfig{
		Bucket: "bucket", AccessKey: "key", SecretKey: "secret",
		Region: "us-east-1", S3Endpoint: endpoint,
	}}}
}

func TestS3_KeepsHTTPS(t *testing.T) {
	var plainRequests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		plainRequests.Add(1)
	}))
	defer srv.Close()

	_, err := s3App(strings.Replace(srv.URL, "http://", "https://", 1)).NewS3Client()
	require.Error(t, err, "the server does not speak TLS")
	require.Zero(t, plainRequests.Load(), "an https endpoint must not be contacted over http")
}

func TestS3_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bucket" {
			return
		}
		w.WriteHeader(http.StatusNotFound)
		if r.Method == http.MethodGet {
			w.Write([]byte(`<Error><Code>NoSuchKey</Code></Error>`))
		}
	}))
	defer srv.Close()

	client, err := s3App(srv.URL).NewS3Client()
	require.NoError(t, err)

	_, err = client.ItemSize(t.Context(), "files/1")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = client.GetItem(t.Context(), "files/1")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestS3_OpenItemRequestsOnlyWhatIsRead(t *testing.T) {
	const content = "0123456789"
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			ranges = append(ranges, r.Header.Get("Range"))
		}
		http.ServeContent(w, r, "", time.Unix(1000, 0), strings.NewReader(content))
	}))
	defer srv.Close()

	client, err := s3App(srv.URL).NewS3Client()
	require.NoError(t, err)
	item, err := client.OpenItem(t.Context(), "files/1")
	require.NoError(t, err)
	defer item.Close()
	require.Equal(t, int64(1000), item.ModTime.Unix())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Range", "bytes=6-8")
	w := httptest.NewRecorder()
	http.ServeContent(w, req, "a.pdf", item.ModTime, item)
	require.Equal(t, http.StatusPartialContent, w.Code)
	require.Equal(t, content[6:9], w.Body.String())
	require.Equal(t, []string{"bytes=6-"}, ranges)

	_, err = item.Seek(0, io.SeekStart)
	require.NoError(t, err)
	all, err := io.ReadAll(item)
	require.NoError(t, err)
	require.Equal(t, content, string(all))
}
