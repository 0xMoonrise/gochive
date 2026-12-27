package handlers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"

	"github.com/0xMoonrise/gochive/internal/core"
	"github.com/0xMoonrise/gochive/internal/database"
	"github.com/0xMoonrise/gochive/internal/utils"
)

func storedAsPDF(ctx context.Context, app *core.App, id int) (bool, error) {
	obj, err := app.Storage.GetItem(ctx, path.Join("files", strconv.Itoa(id)))
	if err != nil {
		return false, err
	}
	defer obj.Reader.Close()

	head, err := io.ReadAll(io.LimitReader(obj.Reader, 512))
	if err != nil {
		return false, err
	}
	return utils.DetectContentType(head) == "application/pdf", nil
}

func SetEditFile(app *core.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filename := r.FormValue("filename")
		editorial := r.FormValue("editorial")

		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			slog.Warn("cannot convert the id parameter", "error", err)
			Error(w, http.StatusBadRequest, "something went wrong")
			return
		}

		if !utils.ValidateFilename(filename) {
			slog.Warn("invalid filename", "id", id)
			Error(w, http.StatusBadRequest, "extension not allowed")
			return
		}

		if utils.IsTooLong(editorial) {
			Error(w, http.StatusBadRequest, "editorial too long")
			return
		}

		if utils.IsTooLong(filename) {
			Error(w, http.StatusBadRequest, "filename too long")
			return
		}

		current, err := app.DB.Queries.GetArchiveById(r.Context(), id)
		if err != nil {
			lookupError(w, err, id)
			return
		}

		// The extension decides how a file is shown, backed up and deleted, so
		// it can only change to the one that matches the stored content.
		if utils.IsMarkdown(filename) != utils.IsMarkdown(current) {
			isPDF, err := storedAsPDF(r.Context(), app, id)
			if err != nil {
				slog.Error("cannot check the stored file", "error", err, "id", id)
				Error(w, http.StatusInternalServerError, "something went wrong")
				return
			}
			if isPDF == utils.IsMarkdown(filename) {
				Error(w, http.StatusBadRequest, "extension does not match the file content")
				return
			}
		}

		err = app.DB.Queries.SetEditFile(r.Context(), database.SetEditFileParams{
			Filename:  filename,
			Editorial: editorial,
			ID:        id,
		})

		if err != nil {
			slog.Error("cannot update the values in to the data base", "error", err)
			Error(w, http.StatusInternalServerError, "something went wrong")
			return
		}

		JSON(w, http.StatusOK, Success{
			Status: "resource updated",
		})
	}
}
