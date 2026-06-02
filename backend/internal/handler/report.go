package handler

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"report-share/internal/config"
	"report-share/internal/middleware"
	"report-share/internal/repository"
	"report-share/internal/service"
)

// ReportHandler handles report-related HTTP requests.
type ReportHandler struct {
	queries *repository.Queries
	fileSvc *service.FileService
	cfg     *config.Config
}

// NewReportHandler creates a new ReportHandler.
func NewReportHandler(q *repository.Queries, fileSvc *service.FileService, cfg *config.Config) *ReportHandler {
	return &ReportHandler{
		queries: q,
		fileSvc: fileSvc,
		cfg:     cfg,
	}
}

// reportResponse is the JSON representation of a report returned to clients.
type reportResponse struct {
	ID               int32  `json:"id"`
	Subject          string `json:"subject"`
	Year             int16  `json:"year"`
	MimeType         string `json:"mime_type"`
	OriginalFilename string `json:"original_filename"`
	FileSize         int32  `json:"file_size"`
	DownloadCount    int32  `json:"download_count"`
	UploaderID       int32  `json:"uploader_id"`
	CreatedAt        string `json:"created_at"`
}

// toReportResponse converts a repository.Report to a reportResponse.
func toReportResponse(r repository.Report) reportResponse {
	createdAt := ""
	if r.CreatedAt.Valid {
		createdAt = r.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z")
	}
	return reportResponse{
		ID:               r.ID,
		Subject:          r.Subject,
		Year:             r.Year,
		MimeType:         r.MimeType,
		OriginalFilename: r.OriginalFilename,
		FileSize:         r.FileSize,
		DownloadCount:    r.DownloadCount,
		UploaderID:       r.UploaderID,
		CreatedAt:        createdAt,
	}
}

// ListReports handles GET /api/reports.
func (h *ReportHandler) ListReports(c *gin.Context) {
	subject := c.Query("subject")
	subject = service.NormalizeSubject(subject)

	yearStr := c.Query("year")
	var year int16
	if yearStr != "" {
		y, err := strconv.ParseInt(yearStr, 10, 16)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid year"})
			return
		}
		year = int16(y)
	}

	pageStr := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	limitStr := c.DefaultQuery("limit", "20")
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit < 1 {
		limit = 20
	}
	if limit > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must not exceed 100"})
		return
	}

	offset := (page - 1) * limit

	ctx := c.Request.Context()

	total, err := h.queries.CountReports(ctx, repository.CountReportsParams{
		Subject: subject,
		Year:    year,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	reports, err := h.queries.ListReports(ctx, repository.ListReportsParams{
		Subject:   subject,
		Year:      year,
		OffsetVal: int32(offset),
		LimitVal:  int32(limit),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	responses := make([]reportResponse, len(reports))
	for i, r := range reports {
		responses[i] = toReportResponse(r)
	}

	totalPages := int(math.Ceil(float64(total) / float64(limit)))
	if totalPages < 1 {
		totalPages = 1
	}

	c.JSON(http.StatusOK, gin.H{
		"reports":     responses,
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": totalPages,
	})
}

// DownloadReport handles GET /api/reports/:id/download.
func (h *ReportHandler) DownloadReport(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	ctx := c.Request.Context()
	report, err := h.queries.GetReportByID(ctx, int32(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	filePath := filepath.Join(h.cfg.UploadDir, report.StoredFilename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
		return
	}

	go func() {
		_ = h.queries.IncrementDownloadCount(context.Background(), report.ID)
	}()

	c.FileAttachment(filePath, report.OriginalFilename)
}

// UploadReport handles POST /api/reports.
func (h *ReportHandler) UploadReport(c *gin.Context) {
	subject := c.PostForm("subject")
	if subject == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subject is required"})
		return
	}
	if len([]rune(subject)) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subject must not exceed 100 characters"})
		return
	}

	yearStr := c.PostForm("year")
	if yearStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "year is required"})
		return
	}
	yearInt, err := strconv.Atoi(yearStr)
	if err != nil || yearInt < 1900 || yearInt > 2100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "year must be between 1900 and 2100"})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}

	if err := h.fileSvc.ValidateSize(fileHeader.Size); err != nil {
		if errors.Is(err, service.ErrFileTooLarge) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file too large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	defer f.Close()

	data := make([]byte, fileHeader.Size)
	if _, err := f.Read(data); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	mimeType, ext, err := h.fileSvc.ValidateMIME(data)
	if err != nil {
		if errors.Is(err, service.ErrUnsupportedMIME) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported file type"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	storedFilename, err := h.fileSvc.SaveFile(data, yearInt, ext)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to save file: %v", err)})
		return
	}

	uploaderID := middleware.GetCurrentUserID(c)
	subjectNormalized := service.NormalizeSubject(subject)

	report, err := h.queries.CreateReport(c.Request.Context(), repository.CreateReportParams{
		UploaderID:        uploaderID,
		OriginalFilename:  fileHeader.Filename,
		StoredFilename:    storedFilename,
		Subject:           subject,
		SubjectNormalized: subjectNormalized,
		Year:              int16(yearInt),
		MimeType:          mimeType,
		FileSize:          int32(fileHeader.Size),
		Status:            "approved",
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusCreated, toReportResponse(report))
}

// DeleteReport handles DELETE /api/reports/:id.
func (h *ReportHandler) DeleteReport(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	ctx := c.Request.Context()
	report, err := h.queries.GetReportByID(ctx, int32(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	currentUserID := middleware.GetCurrentUserID(c)
	isAdmin := middleware.GetCurrentUserIsAdmin(c)
	if currentUserID != report.UploaderID && !isAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	rowsAffected, err := h.queries.SoftDeleteReport(ctx, int32(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	if rowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}
