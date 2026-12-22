// Package browsererror takes the errors the web app reports about itself and writes them to the log.
package browsererror

import (
	"log/slog"
	"net/http"

	"github.com/PuraFome/meuRPG/backend/internal/platform/ratelimit"
)

// Path is where the web app sends its errors.
const Path = "/browser-errors"

// Config is what the endpoint needs.
type Config struct {
	Logger *slog.Logger
	// WebDir is the directory of the web build the server serves.
	WebDir string
	// Limiter is the endpoint's own limit, after the per-address one of the API.
	Limiter          *ratelimit.Limiter
	Notifier         *ratelimit.Notifier
	TrustedProxyHops int
}

// New returns the endpoint; ok is false when WebDir has no web build.
func New(_ Config) (handler http.Handler, ok bool) { return nil, false }
