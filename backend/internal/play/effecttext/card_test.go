package effecttext

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestTheAudienceOnTheWireFailsClosed(t *testing.T) {
	t.Parallel()
	for stored, want := range map[string]playv1.EffectAudience{
		"all":     playv1.EffectAudience_EFFECT_AUDIENCE_ALL,
		"owner":   playv1.EffectAudience_EFFECT_AUDIENCE_OWNER,
		"":        playv1.EffectAudience_EFFECT_AUDIENCE_OWNER,
		"unknown": playv1.EffectAudience_EFFECT_AUDIENCE_OWNER,
	} {
		if got := AudienceProto(stored); got != want {
			t.Errorf("AudienceProto(%q) = %v, want %v", stored, got, want)
		}
	}
}
