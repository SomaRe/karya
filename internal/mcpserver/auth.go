package mcpserver

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
)

// minTokenLength rejects tokens short enough to guess.
const minTokenLength = 32

// LoadTokens reads bearer tokens from path: one per line, ignoring blank lines
// and lines starting with #. The file must not be readable by group or others.
func LoadTokens(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("read MCP token file: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("MCP token file %s is accessible by other users; run chmod 600 %s", path, path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read MCP token file: %w", err)
	}
	defer file.Close()

	var tokens []string
	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		token := strings.TrimSpace(scanner.Text())
		if token == "" || strings.HasPrefix(token, "#") {
			continue
		}
		if len(token) < minTokenLength {
			return nil, fmt.Errorf("MCP token on line %d of %s is shorter than %d characters", line, path, minTokenLength)
		}
		tokens = append(tokens, token)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read MCP token file: %w", err)
	}
	if len(tokens) == 0 {
		return nil, errors.New("MCP token file contains no tokens")
	}
	return tokens, nil
}

// requireBearer passes a request on only when its Authorization header carries
// one of tokens. Every token is compared, in constant time, so the response
// time does not reveal which tokens exist.
func requireBearer(tokens []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		matched := 0
		for _, token := range tokens {
			matched |= subtle.ConstantTimeCompare([]byte(strings.TrimSpace(presented)), []byte(token))
		}
		if !ok || matched != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="karya"`)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "unauthorized", "message": "a valid bearer token is required"}})
			return
		}
		next.ServeHTTP(w, r)
	})
}
