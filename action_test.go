package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFormatFilename(t *testing.T) {
	rawDate := "Mon, 02 Jan 2006 15:04:05 -0700"
	tests := []struct {
		name             string
		pattern          string
		originalFilename string
		rawDate          string
		want             string
		wantErr          bool
	}{
		{
			name:             "replace original placeholder",
			pattern:          "prefix_{original}_suffix",
			originalFilename: "test.pdf",
			rawDate:          "not a date",
			want:             "prefix_test.pdf_suffix",
		},
		{
			name:             "replace date placeholder",
			pattern:          "file_{date}.pdf",
			originalFilename: "test.pdf",
			rawDate:          rawDate,
			want:             "file_2006-01-02_15-04-05.pdf",
		},
		{
			name:             "replace year and month placeholders",
			pattern:          "Rent.Receipt.{YYYY}.{MM}.pdf",
			originalFilename: "receipt.pdf",
			rawDate:          rawDate,
			want:             "Rent.Receipt.2006.01.pdf",
		},
		{
			name:             "replace both placeholders",
			pattern:          "{date}_{original}",
			originalFilename: "document.pdf",
			rawDate:          rawDate,
			want:             "2006-01-02_15-04-05_document.pdf",
		},
		{
			name:             "no placeholders",
			pattern:          "static_filename.pdf",
			originalFilename: "test.pdf",
			rawDate:          "not a date",
			want:             "static_filename.pdf",
		},
		{
			name:             "empty pattern",
			pattern:          "",
			originalFilename: "test.pdf",
			rawDate:          rawDate,
			want:             "",
		},
		{
			name:             "multiple occurrences",
			pattern:          "{original}_{date}_{original}",
			originalFilename: "file.pdf",
			rawDate:          rawDate,
			want:             "file.pdf_2006-01-02_15-04-05_file.pdf",
		},
		{
			name:             "unparsable date with date placeholder",
			pattern:          "{YYYY}.{MM}.pdf",
			originalFilename: "test.pdf",
			rawDate:          "invalid date string",
			wantErr:          true,
		},
		{
			name:             "missing date with date placeholder",
			pattern:          "{YYYY}.{MM}.pdf",
			originalFilename: "test.pdf",
			rawDate:          "",
			wantErr:          true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := formatFilename(tt.pattern, tt.originalFilename, tt.rawDate)
			if tt.wantErr {
				if err == nil {
					t.Errorf("formatFilename() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Errorf("formatFilename() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("formatFilename() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseEmailDate(t *testing.T) {
	tests := []struct {
		name    string
		dateStr string
		want    string
		wantErr bool
	}{
		{
			name:    "RFC1123Z format",
			dateStr: "Mon, 02 Jan 2006 15:04:05 -0700",
			want:    "2006-01-02_15-04-05",
		},
		{
			name:    "RFC1123 format",
			dateStr: "Mon, 02 Jan 2006 15:04:05 MST",
			want:    "2006-01-02_15-04-05",
		},
		{
			name:    "single digit day",
			dateStr: "Mon, 2 Jan 2006 15:04:05 -0700",
			want:    "2006-01-02_15-04-05",
		},
		{
			name:    "no weekday",
			dateStr: "2 Jan 2006 15:04:05 -0700",
			want:    "2006-01-02_15-04-05",
		},
		{
			name:    "invalid date",
			dateStr: "invalid date string",
			wantErr: true,
		},
		{
			name:    "empty string",
			dateStr: "",
			wantErr: true,
		},
		{
			name:    "realistic email date",
			dateStr: "Wed, 15 Jan 2024 10:30:45 +0530",
			want:    "2024-01-15_10-30-45",
		},
		{
			name:    "zone comment",
			dateStr: "Tue, 15 Dec 2026 14:44:49 +0530 (IST)",
			want:    "2026-12-15_14-44-49",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseEmailDate(tt.dateStr)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseEmailDate(%q) error = nil, want error", tt.dateStr)
				}
				return
			}
			if err != nil {
				t.Errorf("parseEmailDate(%q) unexpected error: %v", tt.dateStr, err)
				return
			}
			if formatted := got.Format("2006-01-02_15-04-05"); formatted != tt.want {
				t.Errorf("parseEmailDate(%q) = %v, want %v", tt.dateStr, formatted, tt.want)
			}
		})
	}
}

func TestParseEmailDate_RealWorldExamples(t *testing.T) {
	realWorldDates := []struct {
		dateStr string
		want    string
	}{
		{
			dateStr: "Mon, 1 Jan 2024 12:00:00 +0000",
			want:    "2024-01-01_12-00-00",
		},
		{
			dateStr: "Tue, 31 Dec 2023 23:59:59 -0800",
			want:    "2023-12-31_23-59-59",
		},
		{
			dateStr: "Fri, 15 Mar 2024 08:15:30 +0530",
			want:    "2024-03-15_08-15-30",
		},
	}

	for _, tt := range realWorldDates {
		t.Run(tt.dateStr, func(t *testing.T) {
			got, err := parseEmailDate(tt.dateStr)
			if err != nil {
				t.Errorf("parseEmailDate(%q) unexpected error: %v", tt.dateStr, err)
				return
			}
			if formatted := got.Format("2006-01-02_15-04-05"); formatted != tt.want {
				t.Errorf("parseEmailDate(%q) = %v, want %v", tt.dateStr, formatted, tt.want)
			}
		})
	}
}

func TestSaveEmailAsPDF(t *testing.T) {
	dir := t.TempDir()
	if err := saveEmailAsPDF("message-1", "Mon, 02 Jan 2006 15:04:05 -0700", "Subject", "Body", dir, "", false); err != nil {
		t.Fatalf("saveEmailAsPDF() error = %v", err)
	}
	path := filepath.Join(dir, "email_2006-01-02_15-04-05_message-1.pdf")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	if len(data) == 0 || string(data[:min(len(data), 5)]) != "%PDF-" {
		t.Fatalf("saved file is not a PDF: %q", data[:min(len(data), 5)])
	}
}

func TestSaveEmailAsPDF_InvalidDate(t *testing.T) {
	err := saveEmailAsPDF("message-1", "invalid date", "Subject", "Body", t.TempDir(), "", false)
	if err == nil {
		t.Fatal("saveEmailAsPDF() error = nil, want invalid date error")
	}
}

func TestSaveEmailAsPDF_RejectsPathTraversal(t *testing.T) {
	dir := t.TempDir()
	err := saveEmailAsPDF("message-1", "Mon, 02 Jan 2006 15:04:05 -0700", "Subject", "Body", dir, "../outside.pdf", false)
	if err == nil {
		t.Fatal("saveEmailAsPDF() error = nil, want invalid filename error")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "outside.pdf")); !os.IsNotExist(err) {
		t.Errorf("path traversal output exists or could not be checked: %v", err)
	}
}

func TestAttachmentMatchesFilter(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		filter   string
		want     bool
		wantErr  bool
	}{
		{name: "empty filter matches", filename: "report.pdf", want: true},
		{name: "matching filename", filename: "report.pdf", filter: `\.pdf$`, want: true},
		{name: "non-matching filename", filename: "report.txt", filter: `\.pdf$`, want: false},
		{name: "invalid filter returns error", filename: "report.pdf", filter: "[", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := attachmentMatchesFilter(tt.filename, tt.filter)
			if (err != nil) != tt.wantErr {
				t.Fatalf("attachmentMatchesFilter() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Errorf("attachmentMatchesFilter() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateFilename(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		wantErr  bool
	}{
		{name: "plain filename", filename: "receipt.pdf"},
		{name: "parent traversal", filename: "../outside.pdf", wantErr: true},
		{name: "nested traversal", filename: "folder/../outside.pdf", wantErr: true},
		{name: "absolute path", filename: "/tmp/outside.pdf", wantErr: true},
		{name: "backslash path", filename: `..\outside.pdf`, wantErr: true},
		{name: "empty filename", filename: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFilename(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFilename(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
		})
	}
}

func TestParseEmailDate_ConsistentFormat(t *testing.T) {
	dateStr := "Mon, 02 Jan 2006 15:04:05 -0700"
	result, err := parseEmailDate(dateStr)
	if err != nil {
		t.Fatalf("parseEmailDate() unexpected error: %v", err)
	}

	formatted := result.Format("2006-01-02_15-04-05")
	if len(formatted) != 19 {
		t.Errorf("parseEmailDate() result length = %d, want 19 (format: YYYY-MM-DD_HH-MM-SS)", len(formatted))
	}

	if _, err := time.Parse("2006-01-02_15-04-05", formatted); err != nil {
		t.Errorf("parseEmailDate() result %q is not in expected format: %v", formatted, err)
	}
}
