-- name: ListReports :many
SELECT id, uploader_id, original_filename, stored_filename, subject, subject_normalized,
       year, mime_type, file_size, download_count, status, deleted_at, created_at
FROM reports
WHERE deleted_at IS NULL
  AND status = 'approved'
  AND (sqlc.arg(subject)::text = '' OR subject_normalized ILIKE '%' || sqlc.arg(subject)::text || '%')
  AND (sqlc.arg(year)::smallint = 0 OR year = sqlc.arg(year)::smallint)
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_val)::int OFFSET sqlc.arg(offset_val)::int;

-- name: CountReports :one
SELECT COUNT(*) AS count
FROM reports
WHERE deleted_at IS NULL
  AND status = 'approved'
  AND (sqlc.arg(subject)::text = '' OR subject_normalized ILIKE '%' || sqlc.arg(subject)::text || '%')
  AND (sqlc.arg(year)::smallint = 0 OR year = sqlc.arg(year)::smallint);

-- name: GetReportByID :one
SELECT id, uploader_id, original_filename, stored_filename, subject, subject_normalized,
       year, mime_type, file_size, download_count, status, deleted_at, created_at
FROM reports
WHERE id = $1
  AND deleted_at IS NULL
LIMIT 1;

-- name: CreateReport :one
INSERT INTO reports (
  uploader_id, original_filename, stored_filename, subject, subject_normalized,
  year, mime_type, file_size, status
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, uploader_id, original_filename, stored_filename, subject, subject_normalized,
          year, mime_type, file_size, download_count, status, deleted_at, created_at;

-- name: SoftDeleteReport :execrows
UPDATE reports
SET deleted_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: IncrementDownloadCount :exec
UPDATE reports
SET download_count = download_count + 1
WHERE id = $1 AND deleted_at IS NULL;
