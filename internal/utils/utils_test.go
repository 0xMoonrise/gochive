package utils_test

import (
	"bytes"
	"net/http"
	"sync"
	"testing"

	"github.com/0xMoonrise/gochive/internal/utils"
	"github.com/stretchr/testify/assert"
)

var pdf = []byte("%PDF-1.4\n" +
	"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
	"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
	"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>\nendobj\n" +
	"trailer\n<< /Size 4 /Root 1 0 R >>\n" +
	"%%EOF\n")

func TestMakeThumbnail_Concurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			image := &bytes.Buffer{}
			err := utils.MakeThumbnail(bytes.NewReader(pdf), int64(len(pdf)), 0, image)
			assert.NoError(t, err)
			assert.Equal(t, "image/webp", http.DetectContentType(image.Bytes()))
		})
	}
	wg.Wait()
}

func TestMakeThumbnail_InvalidPDF(t *testing.T) {
	data := []byte("not a pdf")
	err := utils.MakeThumbnail(bytes.NewReader(data), int64(len(data)), 0, &bytes.Buffer{})
	assert.Error(t, err)

	// A broken document must not affect the shared pool.
	err = utils.MakeThumbnail(bytes.NewReader(pdf), int64(len(pdf)), 0, &bytes.Buffer{})
	assert.NoError(t, err)
}
