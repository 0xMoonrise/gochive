package core

import (
	"context"
	"database/sql"
	"errors"
	"html/template"
	"io"

	"github.com/0xMoonrise/gochive/internal/config"
	"github.com/0xMoonrise/gochive/internal/database"
)

type Database struct {
	*sql.DB
	*database.Queries
}

type App struct {
	DB        Database
	Storage   Store
	Config    *config.Config
	Templates *template.Template
	closeDB   func() error
}

type Object struct {
	Length      int64
	ContentType string
	Reader      io.ReadCloser
}

// ErrNotFound is returned by a Store when the object does not exist.
var ErrNotFound = errors.New("object not found")

type Store interface {
	// ItemSize returns the size of an object without reading it.
	ItemSize(ctx context.Context, objKey string) (size int64, err error)
	GetItem(ctx context.Context, objKey string) (obj *Object, err error)
	PutItem(ctx context.Context, objKey string, obj *Object) (err error)
	// DelItem succeeds if the object is already gone.
	DelItem(ctx context.Context, objKey string) (err error)
}
