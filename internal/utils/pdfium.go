package utils

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
)

// Each pdfium worker has its own WebAssembly memory, so keep the limit low.
const maxPdfiumWorkers = 2

// getPool compiles the embedded pdfium module on first use. That can take
// seconds, so the pool is shared for the lifetime of the process.
var getPool = sync.OnceValues(func() (pdfium.Pool, error) {
	cache, err := openCompilationCache()
	if err == nil {
		pool, err := initPool(wazero.NewRuntimeConfig().WithCompilationCache(cache))
		if err == nil {
			return pool, nil
		}
		slog.Warn("cannot use the pdfium cache, compiling without it", "error", err)
	} else {
		slog.Warn("pdfium cache is not available", "error", err)
	}

	return initPool(wazero.NewRuntimeConfig())
})

func initPool(runtimeConfig wazero.RuntimeConfig) (pdfium.Pool, error) {
	return webassembly.Init(webassembly.Config{
		MaxIdle:       1,
		MaxTotal:      maxPdfiumWorkers,
		RuntimeConfig: runtimeConfig,
	})
}

// openCompilationCache keeps the compiled module on disk, so that only the
// first run has to compile it.
func openCompilationCache() (wazero.CompilationCache, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return wazero.NewCompilationCacheWithDir(filepath.Join(dir, "gochive"))
}

// WarmUpThumbnails prepares pdfium ahead of time, so that the first upload does
// not have to wait for it.
func WarmUpThumbnails() {
	if _, err := getPool(); err != nil {
		slog.Error("cannot initialize pdfium", "error", err)
	}
}
