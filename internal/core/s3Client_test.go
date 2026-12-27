package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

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
