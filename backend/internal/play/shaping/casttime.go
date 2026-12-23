package shaping

import (
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// DurationOf is the timed duration a cast records: nil when the spell has none.
func DurationOf(osp link.OutsideSpell) *int32 {
	if osp.DurationSeconds <= 0 {
		return nil
	}
	return new(conv.Int32(min(max(osp.DurationSeconds, 1), 1<<30)))
}

// RestOf is the rest that ends the spell, nil for none.
func RestOf(osp link.OutsideSpell) *string {
	if osp.RestEnds == "" {
		return nil
	}
	return &osp.RestEnds
}
