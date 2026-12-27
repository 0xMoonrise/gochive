package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/0xMoonrise/gochive/internal/utils"
)

type fsClient struct {
	Path string
}

func notFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	return err
}

func (c *fsClient) ItemSize(ctx context.Context, objKey string) (int64, error) {
	info, err := os.Stat(path.Join(c.Path, objKey))
	if err != nil {
		return 0, notFound(err)
	}
	return info.Size(), nil
}

func (c *fsClient) OpenItem(ctx context.Context, objKey string) (*Content, error) {
	file, err := os.Open(path.Join(c.Path, objKey))
	if err != nil {
		return nil, notFound(err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &Content{ReadSeekCloser: file, ModTime: info.ModTime()}, nil
}

func (c *fsClient) GetItem(ctx context.Context, objKey string) (obj *Object, err error) {
	pathTo := path.Join(c.Path, objKey)

	file, err := os.Open(pathTo)
	if err != nil {
		return nil, notFound(err)
	}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()

	info, err := file.Stat()
	if err != nil {
		return
	}

	obj = &Object{}
	size := info.Size()
	obj.Length = size
	sniff := min(size, 512)
	buffer := make([]byte, sniff)
	n, err := file.ReadAt(buffer, 0)
	if err != nil && err != io.EOF {
		return nil, err
	}

	obj.ContentType = utils.DetectContentType(buffer[:n])

	obj.Reader = file
	return obj, nil
}

func (c *fsClient) PutItem(ctx context.Context, objKey string, obj *Object) (err error) {
	return utils.WriteFileAtomic(path.Join(c.Path, objKey), obj.Reader)
}

func (c *fsClient) DelItem(
	ctx context.Context,
	objKey string,
) (err error) {

	path := path.Join(c.Path, objKey)
	if err = os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return
	}
	return nil
}

func (app App) NewfsClient() (client *fsClient, err error) {

	if err := os.MkdirAll(app.Config.FS.Root, 0755); err != nil {
		return nil, err
	}

	client = &fsClient{
		Path: app.Config.FS.Root,
	}

	dirs := []string{"images", "files"}
	for _, dir := range dirs {
		path := filepath.Join(client.Path, dir)
		err = os.MkdirAll(path, 0755)
		if err != nil {
			return nil, err
		}
	}

	return client, nil
}
