package handlers

import (
	"log/slog"
	"net/http"
	"path"
	"strconv"

	"github.com/0xMoonrise/gochive/internal/core"
	"github.com/0xMoonrise/gochive/internal/utils"
)

func GetFile(app *core.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		paramID := r.PathValue("id")
		id, err := strconv.Atoi(paramID)
		if err != nil || id <= 0 {
			slog.Warn("invalid id param", "raw", paramID)
			Error(w, http.StatusBadRequest, "Something went wrong")
			return
		}

		filename, err := app.DB.Queries.GetArchiveById(r.Context(), id)
		if err != nil {
			lookupError(w, err, id)
			return
		}

		objKey := path.Join("files", paramID)
		content, err := app.Storage.OpenItem(r.Context(), objKey)
		if err != nil {
			slog.Warn("cannot open file", "error", err, "id", id)
			Error(w, http.StatusNotFound, "Not found")
			return
		}

		defer content.Close()

		// Never trust the detected type: a Markdown file that contains HTML
		// would run its scripts on this origin.
		contentType := "application/pdf"
		if utils.IsMarkdown(filename) {
			contentType = "text/plain; charset=utf-8"
		}
		w.Header().Set("Content-Type", contentType)

		// ServeContent answers range requests, so the PDF viewer can download
		// only the parts it needs.
		http.ServeContent(w, r, "", content.ModTime, content)
	}
}
