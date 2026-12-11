package domain

import (
	"strings"
	"testing"
)

func TestAttachmentName(t *testing.T) {
	for in, want := range map[string]string{
		"shot.png":                         "shot.png",
		"Screen Shot 2026-12-10 (1).png":   "Screen-Shot-2026-12-10-1-.png",
		"../../etc/passwd":                 "passwd",
		`C:\\pics\\a.jpg`:                  "a.jpg",
		".hidden.png":                      "hidden.png",
		"తెలుగు.png":                       "png",
		strings.Repeat("a", 200) + ".webp": strings.Repeat("a", 95) + ".webp",
	} {
		if got, err := AttachmentName(in); err != nil || got != want {
			t.Errorf("AttachmentName(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "..", "///", "---"} {
		if got, err := AttachmentName(in); err == nil {
			t.Errorf("AttachmentName(%q) = %q, want an error", in, got)
		}
	}
}
