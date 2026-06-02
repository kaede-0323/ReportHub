package service

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---- helpers ---------------------------------------------------------------

// pdfMagicBytes returns the minimum bytes that trigger "application/pdf" detection.
func pdfMagicBytes() []byte {
	// PDF files start with "%PDF-"
	header := []byte("%PDF-1.4 fake content padding to reach 512 bytes                              ")
	// Pad to at least 512 bytes so DetectContentType has full sample.
	for len(header) < 512 {
		header = append(header, ' ')
	}
	return header
}

// pngMagicBytes returns valid PNG magic bytes.
func pngMagicBytes() []byte {
	data := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	for len(data) < 512 {
		data = append(data, 0x00)
	}
	return data
}

// jpegMagicBytes returns valid JPEG magic bytes.
func jpegMagicBytes() []byte {
	data := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	for len(data) < 512 {
		data = append(data, 0x00)
	}
	return data
}

// plainTextBytes returns plain text bytes (unsupported MIME type).
func plainTextBytes() []byte {
	data := []byte("This is plain text content.")
	for len(data) < 512 {
		data = append(data, ' ')
	}
	return data
}

// ---- ValidateMIME ----------------------------------------------------------

func TestValidateMIME_PDF(t *testing.T) {
	svc := NewFileService("/tmp")
	mimeType, ext, err := svc.ValidateMIME(pdfMagicBytes())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if mimeType != "application/pdf" {
		t.Errorf("expected mimeType application/pdf, got %q", mimeType)
	}
	if ext != ".pdf" {
		t.Errorf("expected ext .pdf, got %q", ext)
	}
}

func TestValidateMIME_PNG(t *testing.T) {
	svc := NewFileService("/tmp")
	mimeType, ext, err := svc.ValidateMIME(pngMagicBytes())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if mimeType != "image/png" {
		t.Errorf("expected mimeType image/png, got %q", mimeType)
	}
	if ext != ".png" {
		t.Errorf("expected ext .png, got %q", ext)
	}
}

func TestValidateMIME_JPEG(t *testing.T) {
	svc := NewFileService("/tmp")
	mimeType, ext, err := svc.ValidateMIME(jpegMagicBytes())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if mimeType != "image/jpeg" {
		t.Errorf("expected mimeType image/jpeg, got %q", mimeType)
	}
	if ext != ".jpg" {
		t.Errorf("expected ext .jpg, got %q", ext)
	}
}

func TestValidateMIME_UnsupportedType(t *testing.T) {
	svc := NewFileService("/tmp")
	_, _, err := svc.ValidateMIME(plainTextBytes())
	if !errors.Is(err, ErrUnsupportedMIME) {
		t.Errorf("expected ErrUnsupportedMIME, got %v", err)
	}
}

// docxBytes builds a minimal but valid DOCX (Office Open XML) file in memory.
// The gabriel-vasile/mimetype library identifies DOCX by finding word/document.xml
// inside the ZIP container.
func docxBytes() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	ct, _ := zw.Create("[Content_Types].xml")
	ct.Write([]byte(`<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`))
	doc, _ := zw.Create("word/document.xml")
	doc.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p/></w:body></w:document>`))
	zw.Close()
	return buf.Bytes()
}

func TestValidateMIME_DOCX(t *testing.T) {
	svc := NewFileService("/tmp")
	mimeType, ext, err := svc.ValidateMIME(docxBytes())
	if err != nil {
		t.Fatalf("expected no error for DOCX, got: %v", err)
	}
	if mimeType != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Errorf("expected DOCX MIME type, got %q", mimeType)
	}
	if ext != ".docx" {
		t.Errorf("expected ext .docx, got %q", ext)
	}
}

func TestValidateMIME_BareZipRejected(t *testing.T) {
	// A bare ZIP file (without OOXML structure) should be rejected.
	svc := NewFileService("/tmp")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("random.txt")
	f.Write([]byte("not a docx"))
	zw.Close()
	_, _, err := svc.ValidateMIME(buf.Bytes())
	if !errors.Is(err, ErrUnsupportedMIME) {
		t.Errorf("expected ErrUnsupportedMIME for bare ZIP, got %v", err)
	}
}

func TestValidateMIME_ShortData(t *testing.T) {
	svc := NewFileService("/tmp")
	// Data shorter than 512 bytes; should still work without panic.
	data := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	mimeType, ext, err := svc.ValidateMIME(data)
	if err != nil {
		t.Fatalf("expected no error for short PNG data, got: %v", err)
	}
	if mimeType != "image/png" {
		t.Errorf("expected image/png, got %q", mimeType)
	}
	if ext != ".png" {
		t.Errorf("expected .png, got %q", ext)
	}
}

// ---- ValidateSize ----------------------------------------------------------

func TestValidateSize_AtExactLimit(t *testing.T) {
	svc := NewFileService("/tmp")
	if err := svc.ValidateSize(MaxFileSize); err != nil {
		t.Errorf("expected no error at exactly MaxFileSize, got: %v", err)
	}
}

func TestValidateSize_OverLimit(t *testing.T) {
	svc := NewFileService("/tmp")
	err := svc.ValidateSize(MaxFileSize + 1)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("expected ErrFileTooLarge, got %v", err)
	}
}

func TestValidateSize_Zero(t *testing.T) {
	svc := NewFileService("/tmp")
	if err := svc.ValidateSize(0); err != nil {
		t.Errorf("expected no error for zero size, got: %v", err)
	}
}

// ---- SaveFile --------------------------------------------------------------

func TestSaveFile_CreatesFileWithCorrectPath(t *testing.T) {
	dir := t.TempDir()
	svc := NewFileService(dir)

	data := pdfMagicBytes()
	stored, err := svc.SaveFile(data, 2026, ".pdf")
	if err != nil {
		t.Fatalf("SaveFile returned error: %v", err)
	}

	// stored should be "{year}/{uuid}.pdf"
	if !strings.HasPrefix(stored, "2026/") {
		t.Errorf("stored filename should start with '2026/', got %q", stored)
	}
	if !strings.HasSuffix(stored, ".pdf") {
		t.Errorf("stored filename should end with '.pdf', got %q", stored)
	}

	// The actual file must exist on disk.
	fullPath := filepath.Join(dir, stored)
	if _, err := os.Stat(fullPath); err != nil {
		t.Errorf("expected file to exist at %s, got: %v", fullPath, err)
	}
}

func TestSaveFile_ContentMatchesInput(t *testing.T) {
	dir := t.TempDir()
	svc := NewFileService(dir)

	data := pngMagicBytes()
	stored, err := svc.SaveFile(data, 2026, ".png")
	if err != nil {
		t.Fatalf("SaveFile returned error: %v", err)
	}

	read, err := os.ReadFile(filepath.Join(dir, stored))
	if err != nil {
		t.Fatalf("could not read saved file: %v", err)
	}
	if len(read) != len(data) {
		t.Errorf("file content length mismatch: want %d, got %d", len(data), len(read))
	}
}

func TestSaveFile_UniqueFilenames(t *testing.T) {
	dir := t.TempDir()
	svc := NewFileService(dir)

	stored1, err := svc.SaveFile(pdfMagicBytes(), 2026, ".pdf")
	if err != nil {
		t.Fatalf("first SaveFile error: %v", err)
	}
	stored2, err := svc.SaveFile(pdfMagicBytes(), 2026, ".pdf")
	if err != nil {
		t.Fatalf("second SaveFile error: %v", err)
	}
	if stored1 == stored2 {
		t.Errorf("expected unique filenames, but both are %q", stored1)
	}
}

func TestSaveFile_CreatesYearDirectory(t *testing.T) {
	dir := t.TempDir()
	svc := NewFileService(dir)

	_, err := svc.SaveFile(pdfMagicBytes(), 2025, ".pdf")
	if err != nil {
		t.Fatalf("SaveFile error: %v", err)
	}

	yearDir := filepath.Join(dir, "2025")
	info, err := os.Stat(yearDir)
	if err != nil {
		t.Fatalf("year directory not created: %v", err)
	}
	if !info.IsDir() {
		t.Errorf("expected %s to be a directory", yearDir)
	}
}

// ---- DeleteFile ------------------------------------------------------------

func TestDeleteFile_RemovesFile(t *testing.T) {
	dir := t.TempDir()
	svc := NewFileService(dir)

	stored, err := svc.SaveFile(pdfMagicBytes(), 2026, ".pdf")
	if err != nil {
		t.Fatalf("SaveFile error: %v", err)
	}

	if err := svc.DeleteFile(stored); err != nil {
		t.Fatalf("DeleteFile error: %v", err)
	}

	fullPath := filepath.Join(dir, stored)
	if _, err := os.Stat(fullPath); !os.IsNotExist(err) {
		t.Errorf("expected file to be deleted, but it still exists at %s", fullPath)
	}
}

func TestDeleteFile_NonExistentFile(t *testing.T) {
	svc := NewFileService("/tmp")
	err := svc.DeleteFile("2026/nonexistent-uuid.pdf")
	if err == nil {
		t.Error("expected error when deleting non-existent file, got nil")
	}
}
