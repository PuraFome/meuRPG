// Package fight plays the load test's fight on a prepared table.
package fight

import (
	"context"
	"time"

	"github.com/PuraFome/meuRPG/backend/cmd/tableload/internal/table"
)

// Play plays the fight for the duration. It does nothing yet: a run measures
// the preparation of the table.
func Play(context.Context, *table.Table, time.Duration) error { return nil }
