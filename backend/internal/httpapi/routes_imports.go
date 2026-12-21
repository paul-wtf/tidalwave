package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/paul-wtf/tidalwave/backend/internal/imports"
)

const importBusyMsg = "An import is already running"

func writeImportTooLarge(w http.ResponseWriter, limit int64) {
	WriteError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("The file is larger than %d MB", limit/(1024*1024)))
}

func baseImportFilename(name string) string {
	trimmed := strings.TrimRight(name, "/")
	if trimmed == "" {
		return "upload"
	}
	base := path.Base(trimmed)
	if base == "" || base == "." || base == "/" {
		return "upload"
	}
	return base
}

func (s *Server) handleUploadImport(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if !q.Has("filename") {
		WriteValidationError(w, []any{"query", "filename"}, "Field required", "missing")
		return
	}
	filename := q.Get("filename")
	nameLen := utf8.RuneCountInString(filename)
	if nameLen < 1 {
		WriteValidationError(w, []any{"query", "filename"}, "String should have at least 1 character", "string_too_short")
		return
	}
	if nameLen > 255 {
		WriteValidationError(w, []any{"query", "filename"}, "String should have at most 255 characters", "string_too_long")
		return
	}

	limit := s.Settings.ImportMaxBytes
	if declared := r.Header.Get("Content-Length"); declared != "" {
		if n, err := strconv.ParseInt(declared, 10, 64); err == nil && n > limit {
			writeImportTooLarge(w, limit)
			return
		}
	} else if r.ContentLength > limit {
		writeImportTooLarge(w, limit)
		return
	}

	ctx := r.Context()
	active, err := imports.ActiveImport(ctx, s.DB, user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if active != nil {
		WriteError(w, http.StatusConflict, importBusyMsg)
		return
	}

	tmp, err := os.CreateTemp(s.Settings.ImportDir, "tidalwave-import-")
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	tmpPath := tmp.Name()
	keepFile := false
	defer func() {
		if !keepFile {
			_ = os.Remove(tmpPath)
		}
	}()

	var size int64
	buf := make([]byte, 32*1024)
	for {
		n, readErr := r.Body.Read(buf)
		if n > 0 {
			size += int64(n)
			if size > limit {
				_ = tmp.Close()
				writeImportTooLarge(w, limit)
				return
			}
			if _, writeErr := tmp.Write(buf[:n]); writeErr != nil {
				_ = tmp.Close()
				WriteError(w, http.StatusInternalServerError, "Internal server error")
				return
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = tmp.Close()
			WriteError(w, http.StatusBadRequest, "Could not read request body")
			return
		}
	}
	if err := tmp.Close(); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if size == 0 {
		WriteError(w, http.StatusUnprocessableEntity, "The file is empty")
		return
	}

	imp, err := imports.CreateImport(ctx, s.DB, user.ID, baseImportFilename(filename))
	if err != nil {
		if errors.Is(err, imports.ErrImportBusy) {
			WriteError(w, http.StatusConflict, importBusyMsg)
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	keepFile = true
	if s.RunImportFunc != nil {
		s.RunImportFunc(imp.ID, tmpPath, limit)
	} else if s.Pool != nil {
		go imports.RunImport(context.Background(), s.Pool, imp.ID, tmpPath, limit)
	}

	WriteJSON(w, http.StatusAccepted, imports.Serialize(*imp, user.TimezoneOrUTC()))
}

func (s *Server) handleListImports(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	list, err := imports.ListImports(r.Context(), s.DB, user.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	tz := user.TimezoneOrUTC()
	out := make([]imports.SerializedImport, 0, len(list))
	for _, imp := range list {
		out = append(out, imports.Serialize(imp, tz))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetImport(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	importID, ok := parseIntPath(w, r, "import_id")
	if !ok {
		return
	}
	imp, err := imports.GetImport(r.Context(), s.DB, user.ID, importID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if imp == nil {
		WriteError(w, http.StatusNotFound, "Import not found")
		return
	}
	WriteJSON(w, http.StatusOK, imports.Serialize(*imp, user.TimezoneOrUTC()))
}

func (s *Server) handleUndoImport(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	importID, ok := parseIntPath(w, r, "import_id")
	if !ok {
		return
	}
	imp, err := imports.UndoImport(r.Context(), s.DB, user.ID, importID)
	if err != nil {
		if errors.Is(err, imports.ErrImportBusy) {
			WriteError(w, http.StatusConflict, "The import is still running")
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if imp == nil {
		WriteError(w, http.StatusNotFound, "Import not found")
		return
	}
	WriteJSON(w, http.StatusOK, imports.Serialize(*imp, user.TimezoneOrUTC()))
}
