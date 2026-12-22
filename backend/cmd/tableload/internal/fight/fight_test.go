package fight

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/PuraFome/meuRPG/backend/cmd/tableload/internal/script"
	"github.com/PuraFome/meuRPG/backend/cmd/tableload/internal/table"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// server is a table of one player, whose combatant is "pc", against "npc". It
// records who asked for what.
type server struct {
	playv1connect.UnimplementedCombatServiceHandler
	playv1connect.UnimplementedPlayServiceHandler

	mu        sync.Mutex
	encounter *playv1.Encounter
	calls     []string
	revisions []int32
}

func (s *server) note(who, what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, who+" "+what)
}

func (s *server) did(call string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.calls, call)
}

func (s *server) view() *playv1.Encounter {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.encounter
}

func who(h http.Header) string { return h.Get("X-Who") }

func (s *server) GetEncounter(_ context.Context, r *connect.Request[playv1.GetEncounterRequest]) (*connect.Response[playv1.GetEncounterResponse], error) {
	s.note(who(r.Header()), "GetEncounter")
	return connect.NewResponse(&playv1.GetEncounterResponse{Encounter: s.view()}), nil
}

func (s *server) GetTurnOptions(_ context.Context, r *connect.Request[playv1.GetTurnOptionsRequest]) (*connect.Response[playv1.GetTurnOptionsResponse], error) {
	s.note(who(r.Header()), "GetTurnOptions "+r.Msg.GetCombatantId())
	return connect.NewResponse(&playv1.GetTurnOptionsResponse{}), nil
}

func (s *server) GetMoveOptions(context.Context, *connect.Request[playv1.GetMoveOptionsRequest]) (*connect.Response[playv1.GetMoveOptionsResponse], error) {
	return connect.NewResponse(&playv1.GetMoveOptionsResponse{Reachable: []*playv1.ReachableSquare{{Col: 1}}}), nil
}

func (s *server) MoveCombatant(context.Context, *connect.Request[playv1.MoveCombatantRequest]) (*connect.Response[playv1.MoveCombatantResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.encounter.OpportunityOffers = []*playv1.OpportunityOffer{{Id: "o", MoverId: "npc", ReactorId: "pc"}}
	return connect.NewResponse(&playv1.MoveCombatantResponse{}), nil
}

func (s *server) DeclineOpportunity(_ context.Context, r *connect.Request[playv1.DeclineOpportunityRequest]) (*connect.Response[playv1.DeclineOpportunityResponse], error) {
	s.note(who(r.Header()), "DeclineOpportunity")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.encounter.OpportunityOffers = nil
	return connect.NewResponse(&playv1.DeclineOpportunityResponse{}), nil
}

func (s *server) RollDeathSave(_ context.Context, r *connect.Request[playv1.RollDeathSaveRequest]) (*connect.Response[playv1.RollDeathSaveResponse], error) {
	s.note(who(r.Header()), "RollDeathSave")
	return connect.NewResponse(&playv1.RollDeathSaveResponse{}), nil
}

func (s *server) TakeAction(context.Context, *connect.Request[playv1.TakeActionRequest]) (*connect.Response[playv1.TakeActionResponse], error) {
	return connect.NewResponse(&playv1.TakeActionResponse{}), nil
}

func (s *server) EndTurn(_ context.Context, r *connect.Request[playv1.EndTurnRequest]) (*connect.Response[playv1.EndTurnResponse], error) {
	s.note(who(r.Header()), "EndTurn")
	return connect.NewResponse(&playv1.EndTurnResponse{Encounter: s.view()}), nil
}

func (s *server) GetLiveSession(context.Context, *connect.Request[playv1.GetLiveSessionRequest]) (*connect.Response[playv1.GetLiveSessionResponse], error) {
	return connect.NewResponse(&playv1.GetLiveSessionResponse{Vitals: []*playv1.CharacterVitals{{CharacterId: "char", Revision: 4}}}), nil
}

func (s *server) AdjustCharacterVitals(_ context.Context, r *connect.Request[playv1.AdjustCharacterVitalsRequest]) (*connect.Response[playv1.AdjustCharacterVitalsResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revisions = append(s.revisions, r.Msg.GetExpectedRevision())
	return connect.NewResponse(&playv1.AdjustCharacterVitalsResponse{}), nil
}

type named struct {
	name string
	next http.RoundTripper
}

func (n named) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Who", n.name)
	return n.next.RoundTrip(r)
}

func newFightOn(t *testing.T, s *server) *fight {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(playv1connect.NewCombatServiceHandler(s))
	mux.Handle(playv1connect.NewPlayServiceHandler(s))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	person := func(name string) *table.Person {
		return table.NewPerson(name, srv.URL, &http.Client{Transport: named{name: name, next: srv.Client().Transport}})
	}
	return newFight(&table.Table{
		BaseURL: srv.URL, CampaignID: "c", Master: person("master"), Players: []*table.Person{person("player")}, CharacterIDs: []string{"char"},
	}, script.New(1))
}

func pc(hp int32) *playv1.Combatant {
	return &playv1.Combatant{Id: "pc", CharacterId: "char", Kind: playv1.CombatantKind_COMBATANT_KIND_PLAYER, HitPointsMax: proto.Int32(20), HitPointsCurrent: proto.Int32(hp), Placed: true}
}

func npc() *playv1.Combatant {
	return &playv1.Combatant{Id: "npc", CharacterId: "foe", Kind: playv1.CombatantKind_COMBATANT_KIND_NPC, HitPointsMax: proto.Int32(9), HitPointsCurrent: proto.Int32(9), Placed: true, Col: 5}
}

func combat(current string, c ...*playv1.Combatant) *playv1.Encounter {
	return &playv1.Encounter{Id: "e", CurrentCombatantId: current, Round: 1, Combatants: c}
}

func TestATurnStartsFromTheMastersRead(t *testing.T) {
	s := &server{encounter: combat("npc", pc(20), npc())}
	f := newFightOn(t, s)
	// What a player's answer left: an unseen creature's turn names nobody.
	f.enc = combat("", pc(20))
	if err := f.turn(t.Context(), script.Turn{}); err != nil {
		t.Fatal(err)
	}
	if !s.did("master GetTurnOptions npc") {
		t.Errorf("the creature's turn was not played: %v", s.calls)
	}
}

func TestADyingPlayerRollsTheDeathSave(t *testing.T) {
	down := pc(0)
	down.DeathSaveDue = true
	s := &server{encounter: combat("pc", down, npc())}
	f := newFightOn(t, s)
	if err := f.turn(t.Context(), script.Turn{}); err != nil {
		t.Fatal(err)
	}
	if !s.did("player RollDeathSave") {
		t.Errorf("calls = %v", s.calls)
	}
}

func TestAnOpportunityOfferIsAnswered(t *testing.T) {
	s := &server{encounter: combat("npc", pc(20), npc())}
	f := newFightOn(t, s)
	if err := f.turn(t.Context(), script.Turn{}); err != nil {
		t.Fatal(err)
	}
	if !s.did("player DeclineOpportunity") {
		t.Errorf("calls = %v", s.calls)
	}
}

func TestHitPointsComeBackWithTheRevisionOfTheVitals(t *testing.T) {
	s := &server{encounter: combat("pc", pc(2), npc())}
	f := newFightOn(t, s)
	f.restore(t.Context())
	if !slices.Equal(s.revisions, []int32{4}) || f.stats.HealedHP != 18 {
		t.Errorf("revisions = %v, healed %d", s.revisions, f.stats.HealedHP)
	}
}

func (s *server) SetInitiativeOrder(_ context.Context, r *connect.Request[playv1.SetInitiativeOrderRequest]) (*connect.Response[playv1.SetInitiativeOrderResponse], error) {
	s.note(who(r.Header()), "SetInitiativeOrder "+strings.Join(r.Msg.GetCombatantIds(), "+"))
	return connect.NewResponse(&playv1.SetInitiativeOrderResponse{}), nil
}

func TestEachTieIsSettledOnItsOwn(t *testing.T) {
	tied := func(id string, total int32) *playv1.Combatant {
		return &playv1.Combatant{Id: id, Initiative: proto.Int32(total), TieUnresolved: true}
	}
	s := &server{}
	f := newFightOn(t, s)
	f.enc = combat("", tied("a", 15), tied("b", 15), &playv1.Combatant{Id: "c", Initiative: proto.Int32(9)}, tied("d", 4), tied("e", 4))
	if err := f.breakTies(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"master SetInitiativeOrder a+b", "master SetInitiativeOrder d+e"} {
		if !s.did(want) {
			t.Errorf("no %q in %v", want, s.calls)
		}
	}
}

func (s *server) SetCombatantHidden(_ context.Context, r *connect.Request[playv1.SetCombatantHiddenRequest]) (*connect.Response[playv1.SetCombatantHiddenResponse], error) {
	s.note(who(r.Header()), fmt.Sprintf("SetCombatantHidden %s %v", r.Msg.GetCombatantId(), r.Msg.GetHidden()))
	return connect.NewResponse(&playv1.SetCombatantHiddenResponse{}), nil
}

func TestTheMasterShowsTheHiddenCreatures(t *testing.T) {
	hidden := npc()
	hidden.Hidden = true
	s := &server{}
	f := newFightOn(t, s)
	f.enc = combat("", pc(20), hidden)
	if err := f.reveal(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !s.did("master SetCombatantHidden npc false") || s.did("master SetCombatantHidden pc false") {
		t.Errorf("calls = %v", s.calls)
	}
}
