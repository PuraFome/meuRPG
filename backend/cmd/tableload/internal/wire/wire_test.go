package wire_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/PuraFome/meuRPG/backend/cmd/tableload/internal/wire"
	"github.com/PuraFome/meuRPG/backend/internal/platform/safego"
)

type fake struct {
	status int
	header http.Header
}

func (f fake) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: f.status, Header: f.header, Body: io.NopCloser(strings.NewReader("x"))}, nil
}

func request(t *testing.T, path, contentType string) *http.Request {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://api.test"+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", contentType)
	return r
}

func send(t *testing.T, rt http.RoundTripper, r *http.Request) *http.Response {
	t.Helper()
	resp, err := rt.RoundTrip(r)
	if err != nil {
		t.Error(err)
		return nil
	}
	return resp
}

func TestProcedure(t *testing.T) {
	for path, want := range map[string]string{
		"/meurpg.play.v1.PlayService/GetLiveSession": "PlayService/GetLiveSession",
		"/images/5f0c":                "/images/{id}",
		"/images/maps/5f0c/tiles/1/2": "/images/maps/{map}/tiles",
		"/uploads/images":             "/uploads/images",
		"/auth/login":                 "/auth/login",
	} {
		if got := wire.Procedure(path); got != want {
			t.Errorf("Procedure(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestSlotsHoldUntilTheBodyIsClosed(t *testing.T) {
	tr := wire.NewTransport(fake{status: 200, header: http.Header{"X-Request-Id": {"abc"}}}, 1)
	first := send(t, tr, request(t, "/a.v1.S/M", "application/connect+json"))
	done := make(chan struct{})
	safego.Go(nil, "second request", func() {
		defer close(done)
		if resp := send(t, tr, request(t, "/a.v1.S/N", "application/json")); resp != nil {
			_ = resp.Body.Close()
		}
	}, func() {})
	select {
	case <-done:
		t.Fatal("the second request got a slot while the first body was open")
	case <-time.After(30 * time.Millisecond):
	}
	_ = first.Body.Close()
	_ = first.Body.Close() // closing twice frees one slot
	<-done

	s := tr.Stats()
	if s.Slots != 1 || s.PeakSlots != 1 || s.Waited != 1 || s.TotalWait <= 0 || s.MaxWait <= 0 || s.PeakStreams != 1 {
		t.Errorf("stats = %+v", s)
	}
	calls := tr.Calls()
	if len(calls) != 2 || calls[0].Procedure != "S/M" || !calls[0].Stream || calls[0].RequestID != "abc" || calls[0].Outcome != "ok" {
		t.Errorf("calls = %+v", calls)
	}
}

func TestOutcomeOfARefusal(t *testing.T) {
	tr := wire.NewTransport(fake{status: 429, header: http.Header{}}, 2)
	resp := send(t, tr, request(t, "/uploads/images", "multipart/form-data"))
	_ = resp.Body.Close()
	if got := tr.Calls()[0].Outcome; got != "http 429" {
		t.Errorf("outcome = %q", got)
	}
}
