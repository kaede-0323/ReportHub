CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE reports (
  id                  SERIAL PRIMARY KEY,
  uploader_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  original_filename   VARCHAR(255) NOT NULL,
  stored_filename     TEXT NOT NULL,
  subject             TEXT NOT NULL,
  subject_normalized  TEXT NOT NULL,
  year                SMALLINT NOT NULL CHECK (year >= 1900 AND year <= 2100),
  mime_type           TEXT NOT NULL,
  file_size           INTEGER NOT NULL,
  download_count      INTEGER NOT NULL DEFAULT 0,
  status              TEXT NOT NULL DEFAULT 'approved',
  deleted_at          TIMESTAMPTZ,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_reports_subject_normalized_trgm ON reports USING gin(subject_normalized gin_trgm_ops);
CREATE INDEX idx_reports_year        ON reports (year);
CREATE INDEX idx_reports_created_at  ON reports (created_at DESC);
CREATE INDEX idx_reports_active      ON reports (id) WHERE deleted_at IS NULL;
