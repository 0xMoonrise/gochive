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
		obj, err := app.Storage.GetItem(r.Context(), objKey)
		if err != nil {
			Error(w, http.StatusNotFound, "Not found")
			return
		}

		defer obj.Reader.Close()

		// Never trust the detected type: a Markdown file that contains HTML
		// would run its scripts on this origin.
		obj.ContentType = "application/pdf"
		if utils.IsMarkdown(filename) {
			obj.ContentType = "text/plain; charset=utf-8"
		}

		if err := fromStorageObject(w, obj); err != nil {
			slog.Error("failed to stream file to response", "error", err, "id", id)
		}
	}
}
