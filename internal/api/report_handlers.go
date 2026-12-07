package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/reports"
)

// ReportHandler handles post-session CSV and PDF report downloads.
type ReportHandler struct {
	reportService *reports.Service
}

// NewReportHandler creates a new ReportHandler.
func NewReportHandler(reportService *reports.Service) *ReportHandler {
	return &ReportHandler{reportService: reportService}
}

// DownloadCSV generates and downloads a grading/attendance CSV report for a session.
func (h *ReportHandler) DownloadCSV(w http.ResponseWriter, r *http.Request) {
	report, ok := h.loadAuthorizedReport(w, r)
	if !ok {
		return
	}

	csvBytes, err := reports.GenerateCSV(report)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to generate CSV report")
		return
	}

	filename := fmt.Sprintf("session-%s-report.csv", sanitizeFilenamePart(report.PIN))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(csvBytes)
}

// DownloadPDF generates and downloads a formatted post-session PDF report.
func (h *ReportHandler) DownloadPDF(w http.ResponseWriter, r *http.Request) {
	report, ok := h.loadAuthorizedReport(w, r)
	if !ok {
		return
	}

	pdfBytes, err := reports.GeneratePDF(report)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to generate PDF report")
		return
	}

	filename := fmt.Sprintf("session-%s-report.pdf", sanitizeFilenamePart(report.PIN))
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

func (h *ReportHandler) loadAuthorizedReport(w http.ResponseWriter, r *http.Request) (*reports.SessionReport, bool) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return nil, false
	}

	sessionID := strings.TrimSpace(r.PathValue("id"))
	if sessionID == "" {
		Error(w, http.StatusBadRequest, "missing session id")
		return nil, false
	}

	report, err := h.reportService.BuildSessionReport(r.Context(), sessionID, claims.UserID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			Error(w, http.StatusNotFound, "session not found")
			return nil, false
		}
		if errors.Is(err, db.ErrForbidden) {
			Error(w, http.StatusForbidden, "forbidden: access denied")
			return nil, false
		}
		Error(w, http.StatusInternalServerError, "failed to build session report")
		return nil, false
	}

	return report, true
}

func sanitizeFilenamePart(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "export"
	}
	return b.String()
}
