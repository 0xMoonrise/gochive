package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xMoonrise/gochive/internal/config"
	"github.com/0xMoonrise/gochive/internal/core"
	"github.com/0xMoonrise/gochive/internal/database"
	"github.com/stretchr/testify/require"
)

const pdfContent = "%PDF-1.4 complete content"

func newBackupApp(t *testing.T) *core.App {
	t.Helper()
	app := core.NewApp()
	app.Config = &config.Config{
		Mode: config.FS,
		Data: t.TempDir(),
		FS:   config.FSClientConfig{Root: t.TempDir()},
	}
	require.NoError(t, app.Run(core.StageDB, core.StageStorage))
	t.Cleanup(func() { app.Cleanup() })
	return app
}

func addFile(t *testing.T, app *core.App, filename string, objects map[string]string) {
	t.Helper()
	_, err := app.DB.Queries.InsertFile(t.Context(), database.InsertFileParams{Filename: filename})
	require.NoError(t, err)
	for key, content := range objects {
		require.NoError(t, app.Storage.PutItem(t.Context(), key, &core.Object{Reader: io.NopCloser(strings.NewReader(content))}))
	}
}

// brokenStore fails in the middle of every download.
type brokenStore struct{ core.Store }

func (s brokenStore) GetItem(context.Context, string) (*core.Object, error) {
	partial := io.MultiReader(strings.NewReader("%PDF"), errReader{})
	return &core.Object{Reader: io.NopCloser(partial)}, nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestBackup_InterruptedCopyIsRetried(t *testing.T) {
	app := newBackupApp(t)
	addFile(t, app, "a.pdf", map[string]string{"files/1": pdfContent, "images/1": "RIFF"})
	backup := t.TempDir()
	storage := app.Storage

	app.Storage = brokenStore{storage}
	require.Error(t, runBackup(t.Context(), app, backup))
	require.NoFileExists(t, filepath.Join(backup, "files/1"))

	app.Storage = storage
	require.NoError(t, runBackup(t.Context(), app, backup))
	got, err := os.ReadFile(filepath.Join(backup, "files/1"))
	require.NoError(t, err)
	require.Equal(t, pdfContent, string(got))
}

func TestBackup_ReplacesTruncatedCopy(t *testing.T) {
	app := newBackupApp(t)
	addFile(t, app, "a.pdf", map[string]string{"files/1": pdfContent, "images/1": "RIFF"})
	backup := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(backup, "files"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(backup, "files/1"), []byte("%PDF"), 0o644))

	require.NoError(t, runBackup(t.Context(), app, backup))
	got, err := os.ReadFile(filepath.Join(backup, "files/1"))
	require.NoError(t, err)
	require.Equal(t, pdfContent, string(got))
}

func TestBackup_MissingObjects(t *testing.T) {
	app := newBackupApp(t)
	addFile(t, app, "no-thumbnail.pdf", map[string]string{"files/1": pdfContent})
	backup := t.TempDir()
	require.NoError(t, runBackup(t.Context(), app, backup), "a thumbnail can be recreated")

	addFile(t, app, "lost.pdf", nil)
	addFile(t, app, "c.md", map[string]string{"files/3": "# c"})
	require.ErrorIs(t, runBackup(t.Context(), app, backup), core.ErrNotFound)
	require.FileExists(t, filepath.Join(backup, "gochive.db"))
	require.FileExists(t, filepath.Join(backup, "files/3"))
}

type recordingStore struct {
	core.Store
	contentType chan string
}

func (s recordingStore) PutItem(ctx context.Context, key string, obj *core.Object) error {
	s.contentType <- obj.ContentType
	return s.Store.PutItem(ctx, key, obj)
}

func TestRestore(t *testing.T) {
	app := newBackupApp(t)
	addFile(t, app, "a.pdf", map[string]string{"files/1": pdfContent})
	backup := t.TempDir()
	require.NoError(t, runBackup(t.Context(), app, backup))

	restored := newBackupApp(t)
	require.NoError(t, restored.Cleanup())
	types := make(chan string, 1)
	restored.Storage = recordingStore{restored.Storage, types}
	require.NoError(t, runRestore(t.Context(), restored, backup))
	require.Equal(t, "application/pdf", <-types)

	require.NoError(t, restored.Run(core.StageDB))
	name, err := restored.DB.Queries.GetArchiveById(t.Context(), 1)
	require.NoError(t, err)
	require.Equal(t, "a.pdf", name)

	obj, err := restored.Storage.GetItem(t.Context(), "files/1")
	require.NoError(t, err)
	defer obj.Reader.Close()
	got, err := io.ReadAll(obj.Reader)
	require.NoError(t, err)
	require.Equal(t, pdfContent, string(got))
}
