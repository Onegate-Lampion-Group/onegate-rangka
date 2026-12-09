package storage

import (
	"strings"
	"testing"
)

func TestValidateUploadAndContentDisposition(t *testing.T) {
	if err := ValidateUpload("image/png", 1024); err != nil {
		t.Fatalf("expected valid png upload, got %v", err)
	}
	if err := ValidateUpload("image/png", MaxUploadBytes+1); err != ErrFileTooLarge {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}
	if err := ValidateUpload("application/x-msdownload", 100); err != ErrUnsupportedMIME {
		t.Fatalf("expected ErrUnsupportedMIME, got %v", err)
	}

	if d := ContentDispositionFor("diagram.svg", "image/svg+xml"); !strings.HasPrefix(d, "attachment;") {
		t.Fatalf("expected attachment disposition for .svg, got %s", d)
	}
	if d := ContentDispositionFor("report.html", "text/html"); !strings.HasPrefix(d, "attachment;") {
		t.Fatalf("expected attachment disposition for .html, got %s", d)
	}
	if d := ContentDispositionFor("photo.png", "image/png"); !strings.HasPrefix(d, "inline;") {
		t.Fatalf("expected inline disposition for .png, got %s", d)
	}
}

func TestParseS3URL(t *testing.T) {
	cfg, err := ParseS3URL("s3://mykey:mysecret@s3.local:9000/rangka-bucket?region=ap-southeast-1&ssl=false")
	if err != nil {
		t.Fatalf("ParseS3URL failed: %v", err)
	}
	if cfg.Endpoint != "http://s3.local:9000" || cfg.Bucket != "rangka-bucket" || cfg.Region != "ap-southeast-1" {
		t.Fatalf("unexpected S3 config: %+v", cfg)
	}
}
