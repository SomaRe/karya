package cmd

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/somare/karya/internal/api"
	"github.com/somare/karya/internal/mcpserver"
	"github.com/spf13/cobra"
)

//go:embed web
var webFS embed.FS

var (
	servePort         int
	serveListen       []string
	serveMCPTokenFile string
)

func init() {
	rootCmd.AddCommand(serveCmd)
	serveCmd.Flags().IntVar(&servePort, "port", 8787, "Port to listen on at 127.0.0.1 when --listen is not given")
	serveCmd.Flags().StringArrayVar(&serveListen, "listen", nil, "Address to listen on, host:port; repeat for several (default 127.0.0.1:<port>)")
	serveCmd.Flags().StringVar(&serveMCPTokenFile, "mcp-token-file", "", "Enable the MCP endpoint at /mcp, accepting the bearer tokens in this file (one per line)")
}

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the Karya web UI and, optionally, the MCP endpoint",
	Long: `Start the web UI and HTTP API, where the user browses, creates projects,
areas, tickets and notes, and edits tickets. Nothing can be deleted there. Writes
are accepted only from the UI's own origin; the UI has no login of its own.

With --mcp-token-file, also serve MCP (streamable HTTP) at /mcp for agents. MCP
requests must send "Authorization: Bearer <token>" with a token from that file.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		addrs, err := listenAddresses(serveListen, servePort)
		if err != nil {
			return err
		}
		staticFS, err := fs.Sub(webFS, "web")
		if err != nil {
			return err
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}

		mux := http.NewServeMux()
		mux.Handle("/", api.NewHandler(staticFS, svc))
		if serveMCPTokenFile != "" {
			tokens, err := mcpserver.LoadTokens(serveMCPTokenFile)
			if err != nil {
				return err
			}
			mux.Handle("/mcp", mcpserver.Handler(svc, buildVersion(), tokens))
		}

		listeners := make([]net.Listener, 0, len(addrs))
		for _, addr := range addrs {
			listener, err := net.Listen("tcp", addr)
			if err != nil {
				for _, open := range listeners {
					_ = open.Close()
				}
				return fmt.Errorf("listen on %s: %w", addr, err)
			}
			listeners = append(listeners, listener)
		}

		server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		errs := make(chan error, len(listeners))
		for _, listener := range listeners {
			mcpNote := ""
			if serveMCPTokenFile != "" {
				mcpNote = fmt.Sprintf(", MCP at http://%s/mcp", listener.Addr())
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Karya serving on http://%s%s\n", listener.Addr(), mcpNote); err != nil {
				return err
			}
			go func(l net.Listener) { errs <- server.Serve(l) }(listener)
		}
		err = <-errs
		_ = server.Close()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	},
}

// listenAddresses returns the explicit --listen addresses, or 127.0.0.1:port.
func listenAddresses(listen []string, port int) ([]string, error) {
	if len(listen) == 0 {
		if port < 1 || port > 65535 {
			return nil, fmt.Errorf("port must be between 1 and 65535")
		}
		return []string{fmt.Sprintf("127.0.0.1:%d", port)}, nil
	}
	addrs := make([]string, 0, len(listen))
	for _, addr := range listen {
		addr = strings.TrimSpace(addr)
		if _, _, err := net.SplitHostPort(addr); err != nil {
			return nil, fmt.Errorf("invalid --listen address %q: want host:port", addr)
		}
		addrs = append(addrs, addr)
	}
	return addrs, nil
}

// buildVersion reports the module version or VCS revision baked in by go build.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && len(setting.Value) >= 7 {
			return setting.Value[:7]
		}
	}
	return "dev"
}
