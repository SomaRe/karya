package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/somare/karya/internal/domain"
)

const pngData = "\x89PNG\r\n\x1a\nrest of the image"

func TestAttachments(t *testing.T) {
	h, svc := seed(t)
	const target = "/api/v1/tickets/APP-1/attachments?project=APP"
	image := map[string]string{"Content-Type": "image/png"}
	post := func(query, body string, headers map[string]string) (int, string) {
		recorder := send(t, h, http.MethodPost, target+query, body, headers)
		return recorder.Code, recorder.Body.String()
	}

	a := decodeStatus[domain.Attachment](t, send(t, h, http.MethodPost, target+"&name=a%20b.png", pngData, image), http.StatusCreated)
	if a.Name != "a-b.png" || a.MIMEType != "image/png" || a.Size != int64(len(pngData)) || *a.Actor != "web" || !strings.HasPrefix(a.File, "APP-1-") {
		t.Fatalf("attachment = %+v", a)
	}
	// The type comes from the data, whatever the request claims.
	gif := decodeStatus[domain.Attachment](t, send(t, h, http.MethodPost, target+"&name=b.png", "GIF89a....", image), http.StatusCreated)
	if gif.MIMEType != "image/gif" || !strings.HasSuffix(gif.File, ".gif") {
		t.Fatalf("gif = %+v", gif)
	}

	for _, tc := range []struct {
		name, query, body string
		headers           map[string]string
		status            int
	}{
		{"taken name", "&name=a-b.png", pngData, image, http.StatusConflict},
		{"no name", "", pngData, image, http.StatusBadRequest},
		{"svg", "&name=c.svg", "<svg xmlns='http://www.w3.org/2000/svg'/>", map[string]string{"Content-Type": "image/svg+xml"}, http.StatusBadRequest},
		{"html", "&name=c.png", "<html><script>", image, http.StatusBadRequest},
		{"empty", "&name=c.png", "", image, http.StatusBadRequest},
		{"too large", "&name=c.png", pngData + strings.Repeat("x", domain.MaxAttachmentSize), image, http.StatusRequestEntityTooLarge},
		{"cross-site", "&name=c.png", pngData, map[string]string{"Content-Type": "image/png", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"foreign Origin", "&name=c.png", pngData, map[string]string{"Content-Type": "image/png", "Sec-Fetch-Site": "", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"form", "&name=c.png", pngData, map[string]string{"Content-Type": "text/plain"}, http.StatusUnsupportedMediaType},
	} {
		if status, body := post(tc.query, tc.body, tc.headers); status != tc.status {
			t.Errorf("%s = %d %s, want %d", tc.name, status, body, tc.status)
		}
	}
	if recorder := send(t, h, http.MethodPost, "/api/v1/tickets/APP-9/attachments?project=APP&name=c.png", pngData, image); recorder.Code != http.StatusNotFound {
		t.Errorf("unknown ticket = %d", recorder.Code)
	}

	var list []domain.Attachment
	requestJSON(t, h, http.MethodGet, target, http.StatusOK, &list)
	if len(list) != 2 || list[0].Name != "a-b.png" {
		t.Fatalf("list = %+v", list)
	}

	file := "/api/v1/files/" + a.File
	got := send(t, h, http.MethodGet, file, "", nil)
	if got.Code != http.StatusOK || got.Body.String() != pngData || got.Header().Get("Content-Type") != "image/png" ||
		got.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(got.Header().Get("Content-Security-Policy"), "default-src 'none'") ||
		!strings.HasPrefix(got.Header().Get("Cache-Control"), "private,") {
		t.Fatalf("file = %d %v", got.Code, got.Header())
	}
	for _, bad := range []string{"nope.png", "..%2Fkarya.db", "../karya.db", "karya.db"} {
		if code := send(t, h, http.MethodGet, "/api/v1/files/"+bad, "", nil).Code; code != http.StatusNotFound {
			t.Errorf("GET %s = %d", bad, code)
		}
	}

	if code := send(t, h, http.MethodDelete, file, "", map[string]string{"Sec-Fetch-Site": "cross-site"}).Code; code != http.StatusForbidden {
		t.Fatalf("cross-site delete = %d", code)
	}
	if code := send(t, h, http.MethodDelete, file, "", nil).Code; code != http.StatusOK {
		t.Fatalf("delete = %d", code)
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if code := send(t, h, method, file, "", nil).Code; code != http.StatusNotFound {
			t.Fatalf("%s after delete = %d", method, code)
		}
	}
	// The name is free again, under a different file.
	again := decodeStatus[domain.Attachment](t, send(t, h, http.MethodPost, target+"&name=a-b.png", pngData, image), http.StatusCreated)
	if again.File == a.File {
		t.Fatal("file name was reused")
	}
	if ticket, err := svc.GetTicket(t.Context(), "APP", "APP-1"); err != nil || ticket.Revision != 1 {
		t.Fatalf("ticket = %+v, %v", ticket, err)
	}
}
