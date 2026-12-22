package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/platform/config"
	"github.com/PuraFome/meuRPG/backend/internal/platform/httpserver"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/platform/ratelimit"
)

// The route as the process wires it: the per-address limit, cross-origin protection, and no account on any line.
func TestBrowserErrorsRoute(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"index.html":       `<script src="main-ABCD1234.js" type="module"></script>`,
		"main-ABCD1234.js": "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log := &bytes.Buffer{}
	logger := logging.New(log, slog.LevelDebug)
	policy := ratelimit.NewPolicy(1)
	srv := httpserver.New(httpserver.Config{
		Logger: logger,
		Limit:  ratelimit.Middleware(policy.IP, 0, ratelimit.NewNotifier(logger, "api requests by ip")),
	})
	if err := mountWeb(t.Context(), logger, srv, config.Config{WebDir: dir}, policy); err != nil {
		t.Fatal(err)
	}
	const body = `{"class":"Error","route":"/","build":"main-ABCD1234.js","browser":"chrome","browser_major":150,"frames":[]}`
	send := func(addr, site string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/browser-errors", strings.NewReader(body))
		req.RemoteAddr = addr + ":5000"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", "__Host-meurpg_session=Zorvak4321")
		req.Header.Set("Sec-Fetch-Site", site)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code
	}

	if got := send("192.0.2.1", "cross-site"); got != http.StatusForbidden {
		t.Errorf("another origin: status = %d, want 403", got)
	}
	if strings.Contains(log.String(), "browser error\"") {
		t.Error("a cross-origin report was logged")
	}
	if got := send("192.0.2.1", "same-origin"); got != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", got)
	}
	for _, key := range []string{"user_id", "campaign_id", "Zorvak4321"} {
		if strings.Contains(log.String(), key) {
			t.Errorf("the log has %s: %s", key, log.String())
		}
	}
	for range 9 {
		send("192.0.2.1", "same-origin")
	}
	if got := send("192.0.2.1", "same-origin"); got != http.StatusTooManyRequests {
		t.Errorf("an eleventh report: status = %d, want 429", got)
	}
	if got := send("192.0.2.2", "same-origin"); got != http.StatusNoContent {
		t.Errorf("another address: status = %d, want 204", got)
	}
}
