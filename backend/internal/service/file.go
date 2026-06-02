package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gabriel-vasile/mimetype"
)

// ErrUnsupportedMIME is returned when the file's MIME type is not in the allowed list.
var ErrUnsupportedMIME = errors.New("unsupported file type")

// ErrFileTooLarge is returned when the file size exceeds the maximum allowed size.
var ErrFileTooLarge = errors.New("file too large")

// MaxFileSize is the maximum allowed file size in bytes (50MB).
const MaxFileSize = 52_428_800

// allowedMIME maps permitted MIME types to their file extensions.
var allowedMIME = map[string]string{
	"application/pdf": ".pdf",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
	"image/png":  ".png",
	"image/jpeg": ".jpg",
}

// FileService handles file validation and storage operations.
type FileService struct {
	uploadDir string
}

// NewFileService creates a new FileService with the given upload directory.
func NewFileService(uploadDir string) *FileService {
	return &FileService{uploadDir: uploadDir}
}

// ValidateMIME inspects the file data to detect its MIME type using magic bytes.
// Returns the MIME type, file extension, and an error if the type is not allowed.
// Uses gabriel-vasile/mimetype which correctly identifies Office Open XML formats
// (e.g. docx) that would otherwise be detected as application/zip.
func (s *FileService) ValidateMIME(data []byte) (mimeType string, ext string, err error) {
	detected := mimetype.Detect(data)
	mimeStr := detected.String()

	extension, ok := allowedMIME[mimeStr]
	if !ok {
		return "", "", ErrUnsupportedMIME
	}
	return mimeStr, extension, nil
}

// ValidateSize returns ErrFileTooLarge when size exceeds MaxFileSize.
func (s *FileService) ValidateSize(size int64) error {
	if size > MaxFileSize {
		return ErrFileTooLarge
	}
	return nil
}

// SaveFile persists data under {uploadDir}/{year}/{uuid}{ext} and returns
// the stored filename as a path relative to uploadDir: "{year}/{uuid}{ext}".
func (s *FileService) SaveFile(data []byte, year int, ext string) (storedFilename string, err error) {
	dirPath := filepath.Join(s.uploadDir, fmt.Sprintf("%d", year))
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return "", fmt.Errorf("create upload directory: %w", err)
	}

	id, err := newUUID()
	if err != nil {
		return "", fmt.Errorf("generate file name: %w", err)
	}

	filename := id + ext
	fullPath := filepath.Join(dirPath, filename)

	if err := os.WriteFile(fullPath, data, 0644); err != nil {
		return "", fmt.Errorf("write file: %w", err)
	}

	return fmt.Sprintf("%d/%s", year, filename), nil
}

// DeleteFile removes the file at {uploadDir}/{storedFilename}.
// storedFilename should be in "{year}/{uuid}{ext}" format.
func (s *FileService) DeleteFile(storedFilename string) error {
	fullPath := filepath.Join(s.uploadDir, storedFilename)
	if err := os.Remove(fullPath); err != nil {
		return fmt.Errorf("delete file: %w", err)
	}
	return nil
}

// newUUID generates a random UUID (version 4) string without external dependencies.
func newUUID() (string, error) {
	var uuid [16]byte
	if _, err := rand.Read(uuid[:]); err != nil {
		return "", err
	}
	// Set version 4 and variant bits per RFC 4122.
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	uuid[8] = (uuid[8] & 0x3f) | 0x80

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4],
		uuid[4:6],
		uuid[6:8],
		uuid[8:10],
		uuid[10:16],
	), nil
}
