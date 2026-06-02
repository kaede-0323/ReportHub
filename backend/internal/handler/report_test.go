package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"report-share/internal/config"
	"report-share/internal/repository"
	"report-share/internal/service"
)

// ─── Mock infrastructure ────────────────────────────────────────────────────

// mockRow implements pgx.Row.
type mockRow struct {
	scanFn func(dest ...any) error
}

func (r *mockRow) Scan(dest ...any) error { return r.scanFn(dest...) }

// mockRows implements pgx.Rows and yields zero or more repository.Report rows.
type mockRows struct {
	reports []repository.Report
	index   int
}

func (r *mockRows) Close()                                        {}
func (r *mockRows) Err() error                                    { return nil }
func (r *mockRows) CommandTag() pgconn.CommandTag                 { return pgconn.CommandTag{} }
func (r *mockRows) FieldDescriptions() []pgconn.FieldDescription  { return nil }
func (r *mockRows) Next() bool                                    { return r.index < len(r.reports) }
func (r *mockRows) Values() ([]any, error)                        { return nil, nil }
func (r *mockRows) RawValues() [][]byte                           { return nil }
func (r *mockRows) Conn() *pgx.Conn                               { return nil }
func (r *mockRows) Scan(dest ...any) error {
	rep := r.reports[r.index]
	r.index++
	*(dest[0].(*int32)) = rep.ID
	*(dest[1].(*int32)) = rep.UploaderID
	*(dest[2].(*string)) = rep.OriginalFilename
	*(dest[3].(*string)) = rep.StoredFilename
	*(dest[4].(*string)) = rep.Subject
	*(dest[5].(*string)) = rep.SubjectNormalized
	*(dest[6].(*int16)) = rep.Year
	*(dest[7].(*string)) = rep.MimeType
	*(dest[8].(*int32)) = rep.FileSize
	*(dest[9].(*int32)) = rep.DownloadCount
	*(dest[10].(*string)) = rep.Status
	// dest[11] (*pgtype.Timestamptz deleted_at) — leave as zero
	// dest[12] (*pgtype.Timestamptz created_at) — leave as zero
	return nil
}

// mockDbtx implements repository.DBTX with configurable behaviour per call.
type mockDbtx struct {
	execFn     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	queryFn    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
}

func (m *mockDbtx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if m.execFn != nil {
		return m.execFn(ctx, sql, args...)
	}
	return pgconn.CommandTag{}, nil
}

func (m *mockDbtx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if m.queryFn != nil {
		return m.queryFn(ctx, sql, args...)
	}
	return &mockRows{}, nil
}

func (m *mockDbtx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if m.queryRowFn != nil {
		return m.queryRowFn(ctx, sql, args...)
	}
	return &mockRow{scanFn: func(dest ...any) error { return pgx.ErrNoRows }}
}

// ─── Helpers ────────────────────────────────────────────────────────────────

// reportRowScan returns a mockRow scanFn that fills in a Report (13 columns).
func reportRowScan(rep repository.Report) func(dest ...any) error {
	return func(dest ...any) error {
		*(dest[0].(*int32)) = rep.ID
		*(dest[1].(*int32)) = rep.UploaderID
		*(dest[2].(*string)) = rep.OriginalFilename
		*(dest[3].(*string)) = rep.StoredFilename
		*(dest[4].(*string)) = rep.Subject
		*(dest[5].(*string)) = rep.SubjectNormalized
		*(dest[6].(*int16)) = rep.Year
		*(dest[7].(*string)) = rep.MimeType
		*(dest[8].(*int32)) = rep.FileSize
		*(dest[9].(*int32)) = rep.DownloadCount
		*(dest[10].(*string)) = rep.Status
		// dest[11] / dest[12]: pgtype.Timestamptz — leave as zero value
		return nil
	}
}

// newReportHandlerWithDB wires a mock DB and a temp upload directory into a ReportHandler.
func newReportHandlerWithDB(db repository.DBTX, uploadDir string) *ReportHandler {
	cfg := &config.Config{AppEnv: "development", UploadDir: uploadDir}
	return NewReportHandler(repository.New(db), service.NewFileService(uploadDir), cfg)
}

// newReportHandlerNoDB uses a no-op mock DB (returns ErrNoRows on any QueryRow).
func newReportHandlerNoDB(uploadDir string) *ReportHandler {
	return newReportHandlerWithDB(&mockDbtx{}, uploadDir)
}

// newReportRouter registers all report routes, injecting the given user identity.
func newReportRouter(h *ReportHandler, userID int32, isAdmin bool) *gin.Engine {
	r := gin.New()
	inject := func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("is_admin", isAdmin)
		c.Next()
	}
	r.GET("/api/reports", inject, h.ListReports)
	r.POST("/api/reports", inject, h.UploadReport)
	r.GET("/api/reports/:id/download", inject, h.DownloadReport)
	r.DELETE("/api/reports/:id", inject, h.DeleteReport)
	return r
}

// buildMultipartRequest constructs a multipart/form-data POST request.
// Pass fileField="" and fileData=nil to omit the file part.
func buildMultipartRequest(t *testing.T, url string, fields map[string]string, fileField, filename string, fileData []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		require.NoError(t, w.WriteField(k, v))
	}
	if fileField != "" && fileData != nil {
		fw, err := w.CreateFormFile(fileField, filename)
		require.NoError(t, err)
		_, err = fw.Write(fileData)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	require.NoError(t, err)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

// testPDFBytes returns minimal PDF magic bytes padded to 512 bytes.
func testPDFBytes() []byte {
	data := []byte("%PDF-1.4 test content padding for MIME detection")
	for len(data) < 512 {
		data = append(data, ' ')
	}
	return data
}

func TestUploadReport_FileTooLarge_Returns400(t *testing.T) {
	// MaxFileSize = 52_428_800 (50 MiB). Write 1 extra byte to trigger the check.
	// Note: this allocates ~50 MiB to verify the handler-level guard.
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	bigData := make([]byte, service.MaxFileSize+1)
	copy(bigData, []byte("%PDF-1.4 "))

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "Math", "year": "2024"},
		"file", "big.pdf", bigData)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp["error"], "too large")
}

func TestUploadReport_YearBoundaries_Returns201(t *testing.T) {
	for _, yearStr := range []string{"1900", "2100"} {
		t.Run("year="+yearStr, func(t *testing.T) {
			uploadDir := t.TempDir()
			var year int16
			if yearStr == "1900" {
				year = 1900
			} else {
				year = 2100
			}
			rep := repository.Report{
				ID: 1, UploaderID: 1, OriginalFilename: "r.pdf",
				StoredFilename: yearStr + "/uuid.pdf", Subject: "Math",
				Year: year, MimeType: "application/pdf", Status: "approved",
			}
			db := &mockDbtx{
				queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
					return &mockRow{scanFn: reportRowScan(rep)}
				},
			}
			h := newReportHandlerWithDB(db, uploadDir)
			r := newReportRouter(h, 1, false)

			req := buildMultipartRequest(t, "/api/reports",
				map[string]string{"subject": "Math", "year": yearStr},
				"file", "r.pdf", testPDFBytes())
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			assert.Equal(t, http.StatusCreated, w.Code, "year %s should be accepted", yearStr)
		})
	}
}

func TestListReports_WithSubjectFilter_NormalizesSubject(t *testing.T) {
	var capturedSubject string
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, args ...any) pgx.Row {
			if len(args) > 0 {
				if s, ok := args[0].(string); ok {
					capturedSubject = s
				}
			}
			return &mockRow{scanFn: func(dest ...any) error {
				*(dest[0].(*int64)) = 0
				return nil
			}}
		},
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &mockRows{}, nil
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports?subject=Ａｒｔ", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "art", capturedSubject,
		"subject should be NFKC-lowercased before querying")
}

func TestDownloadReport_SoftDeletedReport_Returns404(t *testing.T) {
	// GetReportByID has WHERE deleted_at IS NULL, so soft-deleted reports
	// are indistinguishable from non-existent ones at the handler level.
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error { return pgx.ErrNoRows }}
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports/1/download", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// testPNGBytes returns valid PNG magic bytes.
func testPNGBytes() []byte {
	data := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	for len(data) < 512 {
		data = append(data, 0x00)
	}
	return data
}

// ─── ListReports (task 9.5) ──────────────────────────────────────────────────

func TestListReports_LimitExceeds100_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports?limit=101", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp["error"], "limit")
}

func TestListReports_InvalidYear_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports?year=notanumber", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestListReports_EmptyResult_Returns200WithPagination(t *testing.T) {
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error {
				*(dest[0].(*int64)) = 0 // CountReports
				return nil
			}}
		},
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &mockRows{}, nil // ListReports: 0 rows
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(0), resp["total"])
	assert.Equal(t, float64(1), resp["page"])
	assert.Equal(t, float64(20), resp["limit"])
	assert.Equal(t, float64(1), resp["total_pages"])
	reports, ok := resp["reports"].([]any)
	require.True(t, ok, "reports should be a JSON array")
	assert.Empty(t, reports)
}

func TestListReports_WithReport_Returns200(t *testing.T) {
	rep := repository.Report{
		ID: 1, UploaderID: 10, OriginalFilename: "math.pdf",
		StoredFilename: "2024/uuid.pdf", Subject: "数学",
		SubjectNormalized: "数学", Year: 2024,
		MimeType: "application/pdf", FileSize: 1024,
		DownloadCount: 5, Status: "approved",
	}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error {
				*(dest[0].(*int64)) = 1
				return nil
			}}
		},
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &mockRows{reports: []repository.Report{rep}}, nil
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports?limit=10&page=1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(1), resp["total"])
	assert.Equal(t, float64(1), resp["total_pages"])
	reports, _ := resp["reports"].([]any)
	assert.Len(t, reports, 1)
	first := reports[0].(map[string]any)
	assert.Equal(t, "数学", first["subject"])
	assert.Equal(t, float64(5), first["download_count"])
}

func TestListReports_DefaultPageAndLimit_Returns200(t *testing.T) {
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 0; return nil }}
		},
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) { return &mockRows{}, nil },
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(1), resp["page"])
	assert.Equal(t, float64(20), resp["limit"])
}

// ─── DownloadReport (task 9.5) ───────────────────────────────────────────────

func TestDownloadReport_InvalidID_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports/notanid/download", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestDownloadReport_NotFound_Returns404(t *testing.T) {
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error { return pgx.ErrNoRows }}
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports/999/download", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDownloadReport_FileExists_Returns200AndIncrements(t *testing.T) {
	uploadDir := t.TempDir()
	fileContent := testPDFBytes()
	storedFilename := "2024/test-uuid.pdf"
	fullPath := filepath.Join(uploadDir, storedFilename)
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, fileContent, 0o644))

	rep := repository.Report{
		ID: 7, UploaderID: 1, OriginalFilename: "original.pdf",
		StoredFilename: storedFilename, Subject: "Math",
		Year: 2024, MimeType: "application/pdf",
		FileSize: int32(len(fileContent)), Status: "approved",
	}
	incrementCalled := false
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(rep)}
		},
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			incrementCalled = true
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	h := newReportHandlerWithDB(db, uploadDir)
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports/7/download", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	time.Sleep(20 * time.Millisecond) // wait for goroutine

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, fileContent, w.Body.Bytes())
	assert.True(t, incrementCalled, "IncrementDownloadCount should have been called")
}

func TestDownloadReport_FileMissingOnDisk_Returns404(t *testing.T) {
	uploadDir := t.TempDir()
	rep := repository.Report{
		ID: 1, UploaderID: 1, OriginalFilename: "gone.pdf",
		StoredFilename: "2024/nonexistent.pdf", Subject: "Math",
		Year: 2024, MimeType: "application/pdf", Status: "approved",
	}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(rep)}
		},
	}
	h := newReportHandlerWithDB(db, uploadDir)
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports/1/download", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ─── UploadReport (task 9.6) ─────────────────────────────────────────────────

func TestUploadReport_MissingSubject_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"year": "2024"},
		"file", "test.pdf", testPDFBytes())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp["error"], "subject")
}

func TestUploadReport_MissingYear_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "Math"},
		"file", "test.pdf", testPDFBytes())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp["error"], "year")
}

func TestUploadReport_InvalidYear_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "Math", "year": "notanumber"},
		"file", "test.pdf", testPDFBytes())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUploadReport_YearOutOfRange_Returns400(t *testing.T) {
	for _, year := range []string{"1899", "2101"} {
		t.Run("year="+year, func(t *testing.T) {
			h := newReportHandlerNoDB(t.TempDir())
			r := newReportRouter(h, 1, false)

			req := buildMultipartRequest(t, "/api/reports",
				map[string]string{"subject": "Math", "year": year},
				"file", "test.pdf", testPDFBytes())
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

func TestUploadReport_MissingFile_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "Math", "year": "2024"},
		"", "", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUploadReport_InvalidMIME_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	badData := make([]byte, 512)
	for i := range badData {
		badData[i] = 'A'
	}
	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "Math", "year": "2024"},
		"file", "test.txt", badData)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp["error"], "unsupported")
}

func TestUploadReport_ValidPDF_Returns201(t *testing.T) {
	uploadDir := t.TempDir()
	returnedReport := repository.Report{
		ID: 42, UploaderID: 1, OriginalFilename: "report.pdf",
		StoredFilename: "2024/fakeuuid.pdf",
		Subject: "数学", SubjectNormalized: "数学",
		Year: 2024, MimeType: "application/pdf",
		FileSize: 512, DownloadCount: 0, Status: "approved",
	}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(returnedReport)}
		},
	}
	h := newReportHandlerWithDB(db, uploadDir)
	r := newReportRouter(h, 1, false)

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "数学", "year": "2024"},
		"file", "report.pdf", testPDFBytes())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(42), resp["id"])
	assert.Equal(t, "数学", resp["subject"])
	assert.Equal(t, float64(2024), resp["year"])
	assert.Equal(t, "application/pdf", resp["mime_type"])
}

func TestUploadReport_ValidPNG_Returns201(t *testing.T) {
	uploadDir := t.TempDir()
	returnedReport := repository.Report{
		ID: 10, UploaderID: 1, OriginalFilename: "image.png",
		StoredFilename: "2024/uuid.png", Subject: "Art",
		Year: 2024, MimeType: "image/png", FileSize: 512, Status: "approved",
	}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(returnedReport)}
		},
	}
	h := newReportHandlerWithDB(db, uploadDir)
	r := newReportRouter(h, 1, false)

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "Art", "year": "2024"},
		"file", "image.png", testPNGBytes())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "image/png", resp["mime_type"])
}

func TestUploadReport_SubjectNFKCNormalized(t *testing.T) {
	// Full-width subject should be stored as NFKC-normalized.
	uploadDir := t.TempDir()
	var capturedSubjectNormalized string
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			// Capture the subject_normalized argument (position 5 in CreateReport args).
			if len(args) >= 5 {
				if s, ok := args[4].(string); ok {
					capturedSubjectNormalized = s
				}
			}
			rep := repository.Report{
				ID: 1, Subject: "Ａｒｔ", SubjectNormalized: "art",
				Year: 2024, MimeType: "image/png", Status: "approved",
			}
			return &mockRow{scanFn: reportRowScan(rep)}
		},
	}
	h := newReportHandlerWithDB(db, uploadDir)
	r := newReportRouter(h, 1, false)

	req := buildMultipartRequest(t, "/api/reports",
		map[string]string{"subject": "Ａｒｔ", "year": "2024"},
		"file", "image.png", testPNGBytes())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "art", capturedSubjectNormalized, "subject_normalized should be NFKC-lowercased")
}

// ─── DeleteReport (task 9.7) ─────────────────────────────────────────────────

func TestDeleteReport_InvalidID_Returns400(t *testing.T) {
	h := newReportHandlerNoDB(t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodDelete, "/api/reports/notanid", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestDeleteReport_NotFound_Returns404(t *testing.T) {
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: func(dest ...any) error { return pgx.ErrNoRows }}
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodDelete, "/api/reports/999", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDeleteReport_WrongUser_Returns403(t *testing.T) {
	rep := repository.Report{ID: 1, UploaderID: 99, Subject: "Math", Year: 2024, Status: "approved", MimeType: "application/pdf"}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(rep)}
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false) // user 1 is not uploader 99, not admin

	req, _ := http.NewRequest(http.MethodDelete, "/api/reports/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestDeleteReport_Owner_Returns200(t *testing.T) {
	rep := repository.Report{ID: 1, UploaderID: 1, Subject: "Math", Year: 2024, Status: "approved", MimeType: "application/pdf"}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(rep)}
		},
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false) // user 1 is the uploader

	req, _ := http.NewRequest(http.MethodDelete, "/api/reports/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "deleted", resp["message"])
}

func TestDeleteReport_Admin_Returns200(t *testing.T) {
	rep := repository.Report{ID: 1, UploaderID: 99, Subject: "Math", Year: 2024, Status: "approved", MimeType: "application/pdf"}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(rep)}
		},
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, true) // user 1 is admin

	req, _ := http.NewRequest(http.MethodDelete, "/api/reports/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestDeleteReport_RaceConditionAfterGet_Returns404(t *testing.T) {
	// GetReportByID succeeds but SoftDeleteReport affects 0 rows (race: deleted between calls).
	rep := repository.Report{ID: 1, UploaderID: 1, Subject: "Math", Year: 2024, Status: "approved", MimeType: "application/pdf"}
	db := &mockDbtx{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRow{scanFn: reportRowScan(rep)}
		},
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, nil // 0 rows affected
		},
	}
	h := newReportHandlerWithDB(db, t.TempDir())
	r := newReportRouter(h, 1, false)

	req, _ := http.NewRequest(http.MethodDelete, "/api/reports/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}
