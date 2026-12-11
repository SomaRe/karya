package domain

import (
	"errors"
	"path"
	"regexp"
	"strings"
	"time"
)

// MaxAttachmentSize is the largest image accepted, in bytes.
const MaxAttachmentSize = 10 << 20

// maxAttachmentName bounds an attachment's name.
const maxAttachmentName = 100

// Attachment is an image belonging to a ticket. Its name is unique within the
// ticket, so descriptions and notes can show it with ![alt](attachment:NAME).
type Attachment struct {
	ID       int64  `json:"id"`
	TicketID int64  `json:"ticket_id"`
	Name     string `json:"name"`
	// File is the name of the stored file, unique across the tracker and never reused.
	File      string    `json:"file"`
	MIMEType  string    `json:"mime_type"`
	Size      int64     `json:"size"`
	Actor     *string   `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
}

// Markdown is the text that shows the attachment in a description or note.
func (a Attachment) Markdown() string { return AttachmentMarkdown(a.Name) }

// AttachmentMarkdown is the text that shows the attachment called name.
func AttachmentMarkdown(name string) string {
	alt := strings.TrimSuffix(name, path.Ext(name))
	return "![" + alt + "](attachment:" + name + ")"
}

var attachmentNameUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// AttachmentName turns a file name or path into an attachment name: its last
// element, with everything but letters, digits, ".", "_" and "-" as hyphens,
// so that it never needs escaping in markdown or a URL.
func AttachmentName(name string) (string, error) {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Trim(attachmentNameUnsafe.ReplaceAllString(name, "-"), "-.")
	if len(name) > maxAttachmentName {
		ext := path.Ext(name)
		if len(ext) > 10 {
			ext = ""
		}
		name = strings.TrimRight(name[:maxAttachmentName-len(ext)], "-.") + ext
	}
	if name == "" {
		return "", errors.New("image name must contain a letter or digit")
	}
	return name, nil
}
