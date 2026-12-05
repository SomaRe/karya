package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	allowed := append(DefaultAllowedHosts([]string{"127.0.0.1:8787", "100.103.108.1:8787"}), "karya.example.com")
	h := HostGuard(allowed, ok)

	cases := map[string]int{
		"127.0.0.1:8787":            http.StatusNoContent,
		"localhost:8787":            http.StatusNoContent,
		"LOCALHOST:8787":            http.StatusNoContent,
		"[::1]:8787":                http.StatusNoContent,
		"100.103.108.1:8787":        http.StatusNoContent,
		"karya.example.com":         http.StatusNoContent,
		"karya.example.com:443":     http.StatusNoContent,
		"localhost:9999":            http.StatusMisdirectedRequest,
		"100.103.108.1:9999":        http.StatusMisdirectedRequest,
		"100.103.108.1":             http.StatusMisdirectedRequest,
		"rebind.attacker.test":      http.StatusMisdirectedRequest,
		"rebind.attacker.test:8787": http.StatusMisdirectedRequest,
		"":                          http.StatusMisdirectedRequest,
	}
	for host, want := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
		req.Host = host
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, req)
		if recorder.Code != want {
			t.Errorf("Host %q = %d, want %d", host, recorder.Code, want)
		}
	}
}

func TestHostGuardWildcardListener(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := HostGuard(DefaultAllowedHosts([]string{"0.0.0.0:8787"}), ok)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "anything.local:8787"
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("wildcard listener = %d", recorder.Code)
	}
}
