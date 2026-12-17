package main

import (
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jung-kurt/gofpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"google.golang.org/api/gmail/v1"
)

type Action struct {
	SubjectFilter        string `json:"subject_filter"`
	Download             bool   `json:"download_attachment"`
	MarkAsRead           bool   `json:"mark_as_read"`
	Delete               bool   `json:"delete_email"`
	SaveTo               string `json:"save_to"`
	PdfPassword          string `json:"pdf_password"`
	FilenamePattern      string `json:"filename_pattern"`
	SaveAsPdf            bool   `json:"save_as_pdf"`
	AttachmentNameFilter string `json:"attachment_name_filter"`
}

type LabelAction struct {
	Label   string   `json:"label"`
	Actions []Action `json:"actions"`
}

// saveEmailAsPDF saves the email content as a PDF file.
func saveEmailAsPDF(emailID, emailDate, subject, body, saveDir string) error {
	if _, err := os.Stat(saveDir); os.IsNotExist(err) {
		return fmt.Errorf("save directory does not exist: %s", saveDir)
	}

	filename := fmt.Sprintf("%s/email_%s_%s.pdf", saveDir, emailDate, emailID)
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetFont("Arial", "", 12)
	pdf.AddPage()

	pdf.CellFormat(0, 10, fmt.Sprintf("Email ID: %s", emailID), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 10, fmt.Sprintf("Date: %s", emailDate), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 10, fmt.Sprintf("Subject: %s", subject), "", 1, "L", false, 0, "")

	// Add a line break
	pdf.Ln(10)

	pdf.MultiCell(0, 10, body, "", "L", false)

	err := pdf.OutputFileAndClose(filename)
	if err != nil {
		return fmt.Errorf("failed to save PDF: %v", err)
	}

	log.Printf("Saved email as PDF: %s", filename)
	return nil
}

func formatFilename(pattern, originalFilename, emailDate string) string {
	// Replace placeholders in the pattern with actual values
	formatted := strings.ReplaceAll(pattern, "{original}", originalFilename)
	formatted = strings.ReplaceAll(formatted, "{date}", emailDate)
	return formatted
}

func parseEmailDate(dateStr string) string {
	// Define possible layouts for parsing email date
	layouts := []string{
		time.RFC1123Z,                    // Example: Mon, 02 Jan 2006 15:04:05 -0700
		time.RFC1123,                     // Example: Mon, 02 Jan 2006 15:04:05 MST
		"Mon, 2 Jan 2006 15:04:05 -0700", // Single-digit day
		"2 Jan 2006 15:04:05 -0700",      // No weekday
	}

	for _, layout := range layouts {
		if parsedTime, err := time.Parse(layout, dateStr); err == nil {
			return parsedTime.Format("2006-01-02_15-04-05")
		}
	}

	// Return "unknown" if parsing fails for all layouts
	log.Printf("ERROR: Failed to parse email date: %s", dateStr)
	return "unknown"
}

func processEmails(service *gmail.Service, userID string, labelAction LabelAction) error {
	log.Printf("Processing label: %s", labelAction.Label)
	for _, action := range labelAction.Actions {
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

				// Parse email date/time
				emailDate := "unknown"
				for _, header := range m.Payload.Headers {
					if header.Name == "Date" {
						emailDate = parseEmailDate(header.Value)
						break
					}
				}

				if action.Download {
					for _, part := range m.Payload.Parts {
						if part.Filename == "" || part.Body.AttachmentId == "" {
							continue
						}

						if action.AttachmentNameFilter != "" {
							matched, err := regexp.MatchString(action.AttachmentNameFilter, part.Filename)
							if err != nil {
								return fmt.Errorf("invalid attachment name filter %q: %w", action.AttachmentNameFilter, err)
							}
							if !matched {
								continue
							}
						}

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
							filename = formatFilename(action.FilenamePattern, part.Filename, emailDate)
						}

						filePath := fmt.Sprintf("%s/%s", dir, filename)
						if err := os.WriteFile(filePath, data, 0644); err != nil {
							return fmt.Errorf("save attachment to %s: %w", filePath, err)
						}
						log.Printf("Saved attachment: %s", filePath)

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

					// Extract body
					if m.Payload.Body != nil && m.Payload.Body.Data != "" {
						data, err := base64.URLEncoding.DecodeString(m.Payload.Body.Data)
						if err != nil {
							return fmt.Errorf("decode body for message %s: %w", msg.Id, err)
						}
						body := string(data)

						if err := saveEmailAsPDF(msg.Id, emailDate, subject, body, action.SaveTo); err != nil {
							return fmt.Errorf("save email %s as PDF: %w", msg.Id, err)
						}
					}
				}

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

			nextPageToken = msgs.NextPageToken
			if nextPageToken == "" {
				break
			}
		}
	}
	return nil
}
