package handlers

import (
	"log/slog"
	"net/http"
	"path"
	"strconv"

	"github.com/0xMoonrise/gochive/internal/core"
)

func GetImage(app *core.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		paramID := r.PathValue("id")
		id, err := strconv.Atoi(paramID)
		if err != nil || id <= 0 {
			slog.Warn("invalid id param", "raw", paramID)
			Error(w, http.StatusBadRequest, "Something went wrong")
			return
		}
		if _, err := app.DB.Queries.GetArchiveById(r.Context(), id); err != nil {
			lookupError(w, err, id)
			return
		}

		objKey := path.Join("images", paramID)
		content, err := app.Storage.OpenItem(r.Context(), objKey)
		if err != nil {
			slog.Warn("image not found", "error", err)
			Error(w, http.StatusNotFound, "not found")
			return
		}

		defer content.Close()

		// Every thumbnail is encoded as WebP.
		w.Header().Set("Content-Type", "image/webp")
		// The browser keeps the image but asks if it changed before using it,
		// so a regenerated thumbnail is visible right away.
		w.Header().Set("Cache-Control", "private, no-cache")

		// ServeContent answers 304 if the browser already has this version.
		http.ServeContent(w, r, "", content.ModTime, content)
	}
}
