// Package table prepares the load test's table over the public API alone:
// seven people, their campaign and characters, the creatures, the map and the
// session.
package table

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"connectrpc.com/connect"

	"github.com/PuraFome/meuRPG/backend/cmd/tableload/internal/plan"
	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1/campaignsv1connect"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1/charactersv1connect"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1/mapsv1connect"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1/rulesv1connect"
)

// maxMasteredCampaigns is the deployed cap of campaigns per master, which the
// load test runs under.
const maxMasteredCampaigns = 10

// Person is one of the seven, signed in.
type Person struct {
	Name string
	// HTTP sends the person's cookie over the table's transport, for the RPCs
	// and the plain routes alike.
	HTTP *http.Client
	base string
}

func (p *Person) options() []connect.ClientOption {
	// JSON, as the web app speaks.
	return []connect.ClientOption{connect.WithProtoJSON()}
}

// Campaigns is the person's client of the campaign service.
func (p *Person) Campaigns() campaignsv1connect.CampaignServiceClient {
	return campaignsv1connect.NewCampaignServiceClient(p.HTTP, p.base, p.options()...)
}

// Characters is the person's client of the character service.
func (p *Person) Characters() charactersv1connect.CharacterServiceClient {
	return charactersv1connect.NewCharacterServiceClient(p.HTTP, p.base, p.options()...)
}

// Content is the person's client of the content service.
func (p *Person) Content() rulesv1connect.ContentServiceClient {
	return rulesv1connect.NewContentServiceClient(p.HTTP, p.base, p.options()...)
}

// Maps is the person's client of the map service.
func (p *Person) Maps() mapsv1connect.MapServiceClient {
	return mapsv1connect.NewMapServiceClient(p.HTTP, p.base, p.options()...)
}

// Play is the person's client of the play service.
func (p *Person) Play() playv1connect.PlayServiceClient {
	return playv1connect.NewPlayServiceClient(p.HTTP, p.base, p.options()...)
}

// Table is the prepared table. CharacterIDs[i] is Players[i]'s.
type Table struct {
	Plan                         plan.Plan
	Master                       *Person
	Players                      []*Person
	CampaignID, SessionID, MapID string
	ImageID                      string
	CharacterIDs, NPCIDs         []string
}

// Config is what a table is prepared with.
type Config struct {
	BaseURL string
	Plan    plan.Plan
	// API carries every request to the API; IdP the ones to the devidp.
	API, IDP http.RoundTripper
}

// Prepare signs the people in and builds the table up to the open session with
// the map shown.
func Prepare(ctx context.Context, cfg Config) (*Table, error) {
	t := &Table{Plan: cfg.Plan}
	steps := []struct {
		name string
		run  func(context.Context) error
	}{
		{"sign-in", func(ctx context.Context) error { return t.signIn(ctx, cfg) }},
		{"campaign", t.campaign},
		{"invites", t.invite},
		{"characters", t.characters},
		{"creatures", t.creatures},
		{"map", t.buildMap},
		{"session", t.session},
	}
	for _, s := range steps {
		if err := s.run(ctx); err != nil {
			return t, fmt.Errorf("prepare the table, %s: %w", s.name, err)
		}
	}
	return t, nil
}

// Close ends the session, when one was opened.
func (t *Table) Close(ctx context.Context) error {
	if t.SessionID == "" {
		return nil
	}
	_, err := t.Master.Play().EndGameSession(ctx, connect.NewRequest(&playv1.EndGameSessionRequest{
		CampaignId: t.CampaignID, GameSessionId: t.SessionID,
	}))
	return err
}

// signIn signs the seven in and takes as the master the first who may still
// create a campaign, so that the same database serves many runs: the API has
// no way to delete one.
func (t *Table) signIn(ctx context.Context, cfg Config) error {
	s := newSigner(cfg.BaseURL, cfg.API, cfg.IDP)
	var people []*Person
	for i := 1; i <= plan.Players+1; i++ {
		cookie, err := s.signIn(ctx, fmt.Sprintf("devidp-mesa-%d", i))
		if err != nil {
			return fmt.Errorf("account %d: %w", i, err)
		}
		people = append(people, &Person{
			Name: fmt.Sprintf("Mesa %d", i), base: cfg.BaseURL,
			HTTP: &http.Client{Transport: cookieTransport{cookie: cookie, next: cfg.API}},
		})
	}
	for i, p := range people {
		mastered, err := mastered(ctx, p)
		if err != nil {
			return err
		}
		if mastered < maxMasteredCampaigns {
			t.Master = p
			t.Players = slices.Delete(slices.Clone(people), i, i+1)
			return nil
		}
	}
	return fmt.Errorf("all %d accounts are masters of %d campaigns: run on another database (DB_NAME)", len(people), maxMasteredCampaigns)
}

func mastered(ctx context.Context, p *Person) (int, error) {
	list, err := p.Campaigns().ListMyCampaigns(ctx, connect.NewRequest(&campaignsv1.ListMyCampaignsRequest{}))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range list.Msg.GetCampaigns() {
		if c.GetMyRole() == campaignsv1.Role_ROLE_MASTER {
			n++
		}
	}
	return n, nil
}
