package utils

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/chai2010/webp"
	"github.com/klippa-app/go-pdfium/requests"
)

// The cards are about 400px tall. This leaves room for wide and HiDPI screens.
const (
	thumbnailWidth     = 800
	thumbnailMaxHeight = 1600
	// At 100 the files are about three times larger with no visible benefit.
	thumbnailQuality = 80
)

func MakeThumbnail(
	reader io.ReadSeeker,
	size int64,
	page int,
	imageBuffer *bytes.Buffer,
) (err error) {

	pool, err := getPool()
	if err != nil {
		return
	}

	instance, err := pool.GetInstance(time.Second * 30)

	if err != nil {
		return
	}

	defer instance.Close()
	doc, err := instance.OpenDocument(&requests.OpenDocument{
		FileReader:     reader,
		FileReaderSize: size,
	})

	if err != nil {
		return
	}

	defer instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{
		Document: doc.Document,
	})

	pageRender, err := instance.RenderPageInPixels(&requests.RenderPageInPixels{
		Width:  thumbnailWidth,
		Height: thumbnailMaxHeight,
		Page: requests.Page{
			ByIndex: &requests.PageByIndex{
				Document: doc.Document,
				Index:    page,
			},
		},
	})

	if err != nil {
		return
	}

	// The image is backed by WebAssembly memory until Cleanup is called.
	defer pageRender.Cleanup()

	if err = webp.Encode(imageBuffer,
		pageRender.Result.Image,
		&webp.Options{Quality: thumbnailQuality}); err != nil {
		return
	}

	return
}

func ValidateFilename(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	return ext == ".pdf" || ext == ".md"
}

func DetectContentType(data []byte) string {
	sniffLen := min(len(data), 512)
	return http.DetectContentType(data[:sniffLen])
}

func IsTooLong(input string) bool {
	return len(input) > 255
}
