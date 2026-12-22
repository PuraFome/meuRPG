package rpcerr_test

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/PuraFome/meuRPG/backend/internal/platform/rpcerr"
)

// refusalWithExtras is a refusal that carries a detail and metadata.
func refusalWithExtras(t *testing.T) *connect.Error {
	t.Helper()
	ce := connect.NewError(connect.CodeFailedPrecondition, errors.New("the offer is gone"))
	detail, err := connect.NewErrorDetail(wrapperspb.String("why"))
	if err != nil {
		t.Fatalf("NewErrorDetail() error = %v", err)
	}
	ce.AddDetail(detail)
	ce.Meta().Set("Retry-After", "3")
	return ce
}

func fromDB(t *testing.T, err error) error {
	t.Helper()
	return rpcerr.FromDB(t.Context(), slog.New(slog.DiscardHandler), "mod", "x", err)
}

func wantSameOnTheWire(t *testing.T, got error, want *connect.Error) {
	t.Helper()
	ce, ok := errors.AsType[*connect.Error](got)
	if !ok {
		t.Fatalf("got %T, want a *connect.Error", got)
	}
	if ce.Code() != want.Code() || ce.Error() != want.Error() {
		t.Errorf("got %v, want %v", ce, want)
	}
	if !reflect.DeepEqual(ce.Details(), want.Details()) {
		t.Errorf("details = %v, want %v", ce.Details(), want.Details())
	}
	if !reflect.DeepEqual(ce.Meta(), want.Meta()) {
		t.Errorf("metadata = %v, want %v", ce.Meta(), want.Meta())
	}
}

func TestTheFinalMarkSurvivesFromDB(t *testing.T) {
	t.Parallel()
	plain := refusalWithExtras(t)
	once := fromDB(t, rpcerr.Final(plain))
	cases := []struct {
		name string
		err  error
	}{
		{"once", once},
		{"twice", fromDB(t, once)},
		{"wrapped on the way", fromDB(t, fmt.Errorf("replay: %w", once))},
		{"marked from inside a wrapper", fromDB(t, rpcerr.Final(fmt.Errorf("replay: %w", plain)))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if !rpcerr.IsFinal(tc.err) {
				t.Errorf("IsFinal(%v) = false, want true", tc.err)
			}
			wantSameOnTheWire(t, tc.err, plain)
		})
	}
	if rpcerr.IsFinal(fromDB(t, plain)) {
		t.Error("IsFinal() = true for a refusal without the mark")
	}
}

func TestFinalKeepsTheCauseForTheTransactionRetry(t *testing.T) {
	t.Parallel()
	got := fromDB(t, rpcerr.Final(fromDB(t, &pgconn.PgError{Code: "40001"})))

	if pg, ok := errors.AsType[*pgconn.PgError](got); !ok || pg.Code != "40001" {
		t.Errorf("the 40001 is out of reach of %v", got)
	}
	if !rpcerr.IsFinal(got) {
		t.Errorf("IsFinal(%v) = false, want true", got)
	}
}

func TestFinalLeavesAnErrorWithoutAConnectErrorAsItCame(t *testing.T) {
	t.Parallel()
	err := errors.New("gone")
	got := rpcerr.Final(err)
	if reflect.ValueOf(got).Pointer() != reflect.ValueOf(err).Pointer() || rpcerr.IsFinal(got) {
		t.Errorf("Final(%v) = %v, want the same error, unmarked", err, got)
	}
}
