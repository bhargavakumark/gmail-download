package main

import (
	"encoding/base64"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jung-kurt/gofpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"google.golang.org/api/gmail/v1"
)

type Action struct {
	SubjectFilter           string `json:"subject_filter"`
	Download                bool   `json:"download_attachment"`
	MarkAsRead              bool   `json:"mark_as_read"`
	Delete                  bool   `json:"delete_email"`
	SaveTo                  string `json:"save_to"`
	PdfPassword             string `json:"pdf_password"`
	FilenamePattern         string `json:"filename_pattern"`
	SaveAsPdf               bool   `json:"save_as_pdf"`
	AttachmentNameFilter    string `json:"attachment_name_filter"`
	ExpectedAttachmentCount int    `json:"expected_attachment_count"`
}

type LabelAction struct {
	Label   string   `json:"label"`
	Actions []Action `json:"actions"`
}

const chromeBinary = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

func findTextParts(part *gmail.MessagePart) (plain, htmlPart string) {
	if part == nil {
		return "", ""
	}
	if part.Body != nil && part.Body.Data != "" {
		switch part.MimeType {
		case "text/plain":
			if plain == "" {
				plain = part.Body.Data
			}
		case "text/html":
			if htmlPart == "" {
				htmlPart = part.Body.Data
			}
		}
	}
	for _, child := range part.Parts {
		childPlain, childHTML := findTextParts(child)
		if plain == "" {
			plain = childPlain
		}
		if htmlPart == "" {
			htmlPart = childHTML
		}
	}
	return plain, htmlPart
}

func extractEmailBody(payload *gmail.MessagePart) (string, bool, error) {
	plain, htmlPart := findTextParts(payload)
	if plain == "" && htmlPart == "" {
		return "", false, fmt.Errorf("no text or html body found")
	}

	if htmlPart != "" {
		data, err := base64.URLEncoding.DecodeString(htmlPart)
		if err != nil {
			return "", false, fmt.Errorf("decode html email body: %w", err)
		}
		return string(data), true, nil
	}

	data, err := base64.URLEncoding.DecodeString(plain)
	if err != nil {
		return "", false, fmt.Errorf("decode text email body: %w", err)
	}
	return string(data), false, nil
}

func renderHTMLToPDF(htmlBody, filePath string) error {
	if _, err := os.Stat(chromeBinary); err != nil {
		return fmt.Errorf("chrome binary unavailable: %s: %w", chromeBinary, err)
	}

	tmpDir, err := os.MkdirTemp("", "gmail-download-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	htmlPath := filepath.Join(tmpDir, "email.html")
	wrapped := "<!DOCTYPE html><html><head><meta charset=\"utf-8\"></head><body>" + htmlBody + "</body></html>"
	if err := os.WriteFile(htmlPath, []byte(wrapped), 0644); err != nil {
		return fmt.Errorf("write html file: %w", err)
	}

	absHTML, err := filepath.Abs(htmlPath)
	if err != nil {
		return fmt.Errorf("resolve html path: %w", err)
	}
	absOut, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("resolve pdf path: %w", err)
	}
	fileURL := (&url.URL{Scheme: "file", Path: absHTML}).String()

	profileDir := filepath.Join(tmpDir, "chrome-profile")
	cmd := exec.Command(chromeBinary,
		"--headless=new",
		"--disable-gpu",
		"--no-pdf-header-footer",
		"--user-data-dir="+profileDir,
		"--print-to-pdf="+absOut,
		fileURL,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("chrome print to pdf: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// saveEmailAsPDF saves the email content as a PDF file.
func saveEmailAsPDF(emailID, rawDate, subject, body, saveDir, filenamePattern string, isHTML bool) error {
	if _, err := os.Stat(saveDir); os.IsNotExist(err) {
		return fmt.Errorf("save directory does not exist: %s", saveDir)
	}

	parsedDate, err := parseEmailDate(rawDate)
	if err != nil {
		return fmt.Errorf("parse email date: %w", err)
	}
	formattedDate := parsedDate.Format("2006-01-02_15-04-05")

	filename := fmt.Sprintf("email_%s_%s.pdf", formattedDate, emailID)
	if filenamePattern != "" {
		filename, err = formatFilename(filenamePattern, "", rawDate)
		if err != nil {
			return fmt.Errorf("format pdf filename: %w", err)
		}
	}

	if err := validateFilename(filename); err != nil {
		return fmt.Errorf("invalid PDF filename: %w", err)
	}
	filePath := filepath.Join(saveDir, filename)

	if isHTML {
		if err := renderHTMLToPDF(body, filePath); err != nil {
			return err
		}
		log.Printf("Saved email as PDF: %s", filePath)
		return nil
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetFont("Arial", "", 12)
	pdf.AddPage()

	pdf.CellFormat(0, 10, fmt.Sprintf("Email ID: %s", emailID), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 10, fmt.Sprintf("Date: %s", formattedDate), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 10, fmt.Sprintf("Subject: %s", subject), "", 1, "L", false, 0, "")

	// Add a line break
	pdf.Ln(10)

	pdf.MultiCell(0, 10, body, "", "L", false)

	if err := pdf.OutputFileAndClose(filePath); err != nil {
		return fmt.Errorf("failed to save PDF: %v", err)
	}

	log.Printf("Saved email as PDF: %s", filePath)
	return nil
}

func validateFilename(filename string) error {
	if filename == "" || filename == "." || filename == ".." ||
		strings.ContainsAny(filename, `/\\`) || filepath.Base(filename) != filename {
		return fmt.Errorf("filename must not contain path separators: %q", filename)
	}
	return nil
}

func formatFilename(pattern, originalFilename, rawDate string) (string, error) {
	formatted := strings.ReplaceAll(pattern, "{original}", originalFilename)

	needsDate := strings.Contains(pattern, "{date}") ||
		strings.Contains(pattern, "{YYYY}") ||
		strings.Contains(pattern, "{MM}")
	if !needsDate {
		return formatted, nil
	}

	parsedTime, err := parseEmailDate(rawDate)
	if err != nil {
		return "", err
	}

	formatted = strings.ReplaceAll(formatted, "{date}", parsedTime.Format("2006-01-02_15-04-05"))
	formatted = strings.ReplaceAll(formatted, "{YYYY}", parsedTime.Format("2006"))
	formatted = strings.ReplaceAll(formatted, "{MM}", parsedTime.Format("01"))
	return formatted, nil
}

func parseEmailDate(dateStr string) (time.Time, error) {
	layouts := []string{
		time.RFC1123Z,                    // Example: Mon, 02 Jan 2006 15:04:05 -0700
		time.RFC1123,                     // Example: Mon, 02 Jan 2006 15:04:05 MST
		"Mon, 2 Jan 2006 15:04:05 -0700", // Single-digit day
		"2 Jan 2006 15:04:05 -0700",      // No weekday
	}

	candidates := []string{dateStr}
	if idx := strings.LastIndex(dateStr, " ("); idx > 0 && strings.HasSuffix(dateStr, ")") {
		candidates = append(candidates, dateStr[:idx])
	}

	for _, candidate := range candidates {
		for _, layout := range layouts {
			if parsedTime, err := time.Parse(layout, candidate); err == nil {
				return parsedTime, nil
			}
		}
	}

	return time.Time{}, fmt.Errorf("cannot parse email date: %q", dateStr)
}

func attachmentMatchesFilter(filename, filter string) (bool, error) {
	if filter == "" {
		return true, nil
	}
	return regexp.MatchString(filter, filename)
}

func attachmentParts(part *gmail.MessagePart) []*gmail.MessagePart {
	if part == nil {
		return nil
	}

	var parts []*gmail.MessagePart
	if part.Filename != "" && part.Body != nil && part.Body.AttachmentId != "" {
		parts = append(parts, part)
	}
	for _, child := range part.Parts {
		parts = append(parts, attachmentParts(child)...)
	}
	return parts
}

func processEmails(service *gmail.Service, userID string, labelAction LabelAction) error {
	log.Printf("Processing label: %s", labelAction.Label)
	for _, action := range labelAction.Actions {
		if action.ExpectedAttachmentCount < 0 {
			return fmt.Errorf("expected_attachment_count must not be negative: %d", action.ExpectedAttachmentCount)
		}
		query := fmt.Sprintf("label:%s subject:%s", labelAction.Label, action.SubjectFilter)
		nextPageToken := ""
		for {
			msgs, err := service.Users.Messages.List(userID).Q(query).PageToken(nextPageToken).Do()
			if err != nil {
				return fmt.Errorf("list messages for label %s: %w", labelAction.Label, err)
			}

			for _, msg := range msgs.Messages {
				m, err := service.Users.Messages.Get(userID, msg.Id).Do()
				if err != nil {
					return fmt.Errorf("retrieve message %s: %w", msg.Id, err)
				}

				rawDate := ""
				for _, header := range m.Payload.Headers {
					if header.Name == "Date" {
						rawDate = header.Value
						break
					}
				}

				savedCount := 0

				if action.Download {
					var parts []*gmail.MessagePart
					for _, part := range attachmentParts(m.Payload) {
						matched, err := attachmentMatchesFilter(part.Filename, action.AttachmentNameFilter)
						if err != nil {
							return fmt.Errorf("invalid attachment name filter %q: %w", action.AttachmentNameFilter, err)
						}
						if matched {
							parts = append(parts, part)
						}
					}

					if action.ExpectedAttachmentCount > 0 && len(parts) != action.ExpectedAttachmentCount {
						log.Printf("Message %s: expected %d matching attachments, found %d; skipping", msg.Id, action.ExpectedAttachmentCount, len(parts))
						continue
					}

					for _, part := range parts {

						attachment, err := service.Users.Messages.Attachments.Get(userID, msg.Id, part.Body.AttachmentId).Do()
						if err != nil {
							return fmt.Errorf("retrieve attachment %s for message %s: %w", part.Filename, msg.Id, err)
						}

						data, err := base64.URLEncoding.DecodeString(attachment.Data)
						if err != nil {
							return fmt.Errorf("decode attachment %s for message %s: %w", part.Filename, msg.Id, err)
						}

						dir := action.SaveTo
						if dir == "" {
							return fmt.Errorf("SaveTo directory is empty for action: %+v", action)
						}
						if _, err := os.Stat(dir); err != nil {
							return fmt.Errorf("SaveTo directory unavailable %s: %w", dir, err)
						}

						// Apply filename pattern
						filename := part.Filename
						if action.FilenamePattern != "" {
							filename, err = formatFilename(action.FilenamePattern, part.Filename, rawDate)
							if err != nil {
								return fmt.Errorf("format filename for message %s: %w", msg.Id, err)
							}
						}

						if err := validateFilename(filename); err != nil {
							return fmt.Errorf("invalid attachment filename for message %s: %w", msg.Id, err)
						}
						filePath := filepath.Join(dir, filename)
						if err := os.WriteFile(filePath, data, 0644); err != nil {
							return fmt.Errorf("save attachment to %s: %w", filePath, err)
						}
						log.Printf("Saved attachment: %s", filePath)
						savedCount++

						if action.PdfPassword != "" && strings.HasSuffix(part.Filename, ".pdf") {
							c := model.NewDefaultConfiguration()
							c.UserPW = action.PdfPassword
							c.Cmd = model.DECRYPT
							if err := api.DecryptFile(filePath, filePath, c); err != nil {
								return fmt.Errorf("decrypt PDF %s: %w", filePath, err)
							}
							log.Printf("Successfully decrypted PDF: %s", filePath)
						}
					}
				}

				if action.SaveAsPdf {
					// Extract subject
					subject := "No Subject"
					for _, header := range m.Payload.Headers {
						if header.Name == "Subject" {
							subject = header.Value
							break
						}
					}

					body, isHTML, err := extractEmailBody(m.Payload)
					if err != nil {
						return fmt.Errorf("extract body for message %s: %w", msg.Id, err)
					}

					if err := saveEmailAsPDF(msg.Id, rawDate, subject, body, action.SaveTo, action.FilenamePattern, isHTML); err != nil {
						return fmt.Errorf("save email %s as PDF: %w", msg.Id, err)
					}
				}

				if action.Download && savedCount == 0 {
					log.Printf("No matching attachment saved for message %s; skipping mark_as_read and delete", msg.Id)
				} else {
					if action.MarkAsRead {
						if _, err := service.Users.Messages.Modify(userID, msg.Id, &gmail.ModifyMessageRequest{
							RemoveLabelIds: []string{"UNREAD"},
						}).Do(); err != nil {
							return fmt.Errorf("mark message %s as read: %w", msg.Id, err)
						}
						log.Printf("Marked email as read: %s", msg.Id)
					}

					if action.Delete {
						log.Printf("Deleting email with ID: %s", msg.Id)
						if err := service.Users.Messages.Delete(userID, msg.Id).Do(); err != nil {
							return fmt.Errorf("delete message %s: %w", msg.Id, err)
						}
					}
				}
			}

			nextPageToken = msgs.NextPageToken
			if nextPageToken == "" {
				break
			}
		}
	}
	return nil
}
