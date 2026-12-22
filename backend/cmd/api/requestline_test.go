package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/PuraFome/meuRPG/backend/internal/identity"
	"github.com/PuraFome/meuRPG/backend/internal/platform/config"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dbtest"
	"github.com/PuraFome/meuRPG/backend/internal/platform/httpserver"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/platform/ratelimit"
	"github.com/PuraFome/meuRPG/backend/internal/platform/secret"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A call refused by the real wiring, against the real database, says why and what it cost the database on its
// request line.
func TestRefusedCallOnTheRealWiringSaysWhyOnTheRequestLine(t *testing.T) {
	pool := dbtest.NewPool(t, "requestline")
	ctx := context.Background()
	logs := &bytes.Buffer{}
	logger := logging.New(logs, slog.LevelInfo)
	content, err := rules.LoadSRD()
	must(t, err)
	m, err := wireModules(logger, pool, content, nil, nil, wireOptions{MonthlyImages: 20})
	must(t, err)
	t.Cleanup(m.play.Close)
	svc, err := identity.New(ctx, identity.Config{
		OIDC: config.OIDC{
			IssuerURL: "http://localhost:1", ClientID: "test", ClientSecret: "test",
			RedirectURL: "http://localhost:8080/auth/callback",
		},
		Store: m.users, Logger: logger,
	})
	must(t, err)
	userID, err := m.users.UpsertUser(ctx, identity.ExternalIdentity{Issuer: "http://x", Subject: "line"})
	must(t, err)
	token, hash := secret.New()
	insertSession(t, pool, hash, userID, time.Now())

	srv := httpserver.New(httpserver.Config{Logger: logger})
	limiter := ratelimit.New(ratelimit.Config{
		PerClient:  ratelimit.Rate{Burst: 100, Every: time.Millisecond},
		Global:     ratelimit.Rate{Burst: 1000, Every: time.Millisecond},
		MaxClients: 100,
	})
	mountModules(srv.Handle, m, svc, connectOptions(logger, nil), limiter, logger)

	const procedure = "/meurpg.campaigns.v1.CampaignService/GetCampaign"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, procedure,
		strings.NewReader(`{"campaignId":"`+uuid.New().String()+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.AddCookie(&http.Cookie{Name: identity.SessionCookieName, Value: token}) //nolint:gosec // G124: a request cookie in a test
	logs.Reset()
	srv.Handler().ServeHTTP(httptest.NewRecorder(), req)

	var line map[string]any
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatalf("want one line at INFO, got %q: %v", logs.String(), err)
	}
	if line["message"] != "http request" || line["code"] != "not_found" {
		t.Errorf("line = %v, want code not_found", line)
	}
	queries, _ := line["db_queries"].(float64)
	ms, _ := line["db_ms"].(float64)
	if queries < 1 || ms <= 0 {
		t.Errorf("db_queries = %v, db_ms = %v, want both above 0", line["db_queries"], line["db_ms"])
	}
}
