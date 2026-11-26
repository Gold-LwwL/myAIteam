package handlers

import (
	"io"
	"net/http"

	"project-center/internal/service"
	"project-center/internal/storage"
)

// UploadReportAttachment stores a file attached to a test report.
func (h *Handler) UploadReportAttachment(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_SUBMIT") {
		permDenied(w, "TEST_SUBMIT")
		return
	}
	reportID := idParam(r, "id")
	report, err := h.Services.Tests.GetReport(r.Context(), reportID)
	if err != nil {
		writeError(w, err)
		return
	}
	data, filename, ok := readUploadedFile(w, r)
	if !ok {
		return
	}
	artifact, err := h.Services.Artifacts.Save(r.Context(), service.SaveArtifactInput{
		ProjectID:    &report.ProjectID,
		TestReportID: &reportID,
		TaskID:       report.TaskID,
		ArtifactType: r.FormValue("type"),
		Filename:     filename,
		Data:         data,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, artifact)
}

// ListReportAttachments returns the attachments of a test report.
func (h *Handler) ListReportAttachments(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_READ") {
		permDenied(w, "TEST_READ")
		return
	}
	artifacts, err := h.Services.Artifacts.ListByReport(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, artifacts)
}

// UploadBugAttachment stores a file attached to a bug.
func (h *Handler) UploadBugAttachment(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_UPDATE") {
		permDenied(w, "BUG_UPDATE")
		return
	}
	bugID := idParam(r, "id")
	bug, err := h.Services.Bugs.Get(r.Context(), bugID)
	if err != nil {
		writeError(w, err)
		return
	}
	data, filename, ok := readUploadedFile(w, r)
	if !ok {
		return
	}
	artifact, err := h.Services.Artifacts.Save(r.Context(), service.SaveArtifactInput{
		ProjectID:    &bug.ProjectID,
		BugID:        &bugID,
		TaskID:       bug.TaskID,
		ArtifactType: r.FormValue("type"),
		Filename:     filename,
		Data:         data,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, artifact)
}

// ListBugAttachments returns the attachments of a bug.
func (h *Handler) ListBugAttachments(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_READ") {
		permDenied(w, "BUG_READ")
		return
	}
	artifacts, err := h.Services.Artifacts.ListByBug(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, artifacts)
}

// DownloadArtifact returns the stored bytes of an attachment.
func (h *Handler) DownloadArtifact(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	data, artifact, err := h.Services.Artifacts.GetContent(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	if artifact.ContentType != "" {
		w.Header().Set("Content-Type", artifact.ContentType)
	}
	w.Header().Set("Content-Disposition", "inline; filename=\""+artifact.Filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// readUploadedFile parses a multipart "file" field, enforcing the size limit.
func readUploadedFile(w http.ResponseWriter, r *http.Request) ([]byte, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, storage.MaxFileSize+1<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		badRequest(w, "invalid multipart form: "+err.Error())
		return nil, "", false
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		validationError(w, "multipart field 'file' is required")
		return nil, "", false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, storage.MaxFileSize+1))
	if err != nil {
		badRequest(w, "read uploaded file failed")
		return nil, "", false
	}
	if len(data) > storage.MaxFileSize {
		validationError(w, "uploaded file is too large")
		return nil, "", false
	}
	return data, header.Filename, true
}