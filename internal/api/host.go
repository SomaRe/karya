package api

import (
	"net"
	"net/http"
	"strings"
)

// HostGuard rejects requests whose Host header is not one of Karya's own names.
//
// Without it, a DNS-rebinding page (an attacker's hostname re-pointed at the
// Tailscale address, which has no login) would be same-origin to the browser
// and could read and write everything. allowed entries are "host:port"
// (matched exactly) or a bare hostname (matched on the hostname, any port).
func HostGuard(allowed []string, next http.Handler) http.Handler {
	exact := map[string]bool{}
	names := map[string]bool{}
	for _, entry := range allowed {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(entry); err == nil {
			exact[entry] = true
		} else {
			names[strings.Trim(entry, "[]")] = true
		}
	}
	if names["*"] {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		name := host
		if h, _, err := net.SplitHostPort(host); err == nil {
			name = h
		}
		if exact[host] || names[strings.Trim(name, "[]")] {
			next.ServeHTTP(w, r)
			return
		}
		writeError(w, http.StatusMisdirectedRequest, "misdirected", "unknown host; start karya serve with --allowed-host to accept it")
	})
}

// DefaultAllowedHosts returns the hosts a set of listen addresses answers to:
// each address itself and, for loopback listeners, the localhost names.
func DefaultAllowedHosts(listen []string) []string {
	var hosts []string
	for _, addr := range listen {
		hosts = append(hosts, addr)
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			continue
		}
		if ip := net.ParseIP(host); (ip != nil && ip.IsLoopback()) || host == "localhost" {
			hosts = append(hosts, net.JoinHostPort("localhost", port), net.JoinHostPort("127.0.0.1", port), net.JoinHostPort("::1", port))
		}
		if host == "" || host == "0.0.0.0" || host == "::" {
			// A wildcard listener answers on every interface; keep the old,
			// permissive behaviour rather than guess the machine's addresses.
			hosts = append(hosts, "*")
		}
	}
	return hosts
}
