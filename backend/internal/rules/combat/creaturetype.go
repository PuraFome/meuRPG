package combat

import "github.com/PuraFome/meuRPG/backend/internal/rules"

// What the creature type of a target changes in a spell (SRD 5.1). The type is the stat block's ("undead", "plant"); a
// creature with no type entry (a character, a creature the master wrote by hand) has none of these rules.

// SpellBlight is Blight, the spell whose save and damage read the target's type.
const SpellBlight = "spell:blight"

// spellTypeEntry is what the creature type of the target changes in one spell.
type spellTypeEntry struct {
	// noUndeadConstruct says the spell has no effect on an undead or a construct (SRD 5.1: "This spell has no effect on
	// undead or constructs").
	noUndeadConstruct bool
	// noUndead says the spell has no effect on an undead alone, a construct still being affected (SRD 5.1, Command: "The
	// spell has no effect if the target is undead").
	noUndead bool
	// hearing says the spell affects a creature only if it can hear the caster (SRD 5.1, Vicious Mockery).
	hearing bool
	// plant says a plant saves with disadvantage and takes the most the damage dice can give (Blight).
	plant bool
}

// spellTypeRules is the one table of the spells that read the creature type of the target, by spell key.
var spellTypeRules = map[string]spellTypeEntry{
	"spell:cure-wounds":       {noUndeadConstruct: true},
	"spell:healing-word":      {noUndeadConstruct: true},
	"spell:mass-cure-wounds":  {noUndeadConstruct: true},
	"spell:mass-healing-word": {noUndeadConstruct: true},
	"spell:prayer-of-healing": {noUndeadConstruct: true},
	"spell:heal":              {noUndeadConstruct: true},
	"spell:mass-heal":         {noUndeadConstruct: true},
	"spell:spare-the-dying":   {noUndeadConstruct: true},
	SpellBlight:               {noUndeadConstruct: true, plant: true},
	"spell:command":           {noUndead: true},
	"spell:vicious-mockery":   {hearing: true},
}

// LifeMagicNoEffect says the spell does nothing to a creature of the type: it is a spell of the table that has no effect on
// undead or constructs, and the type is one of them.
func LifeMagicNoEffect(spellKey, creatureType string) bool {
	return spellTypeRules[spellKey].noUndeadConstruct && rules.LayOnHandsNoEffect(creatureType)
}

// SpellNeedsHearing says the spell affects a target only if it can hear the caster (Vicious Mockery): the table's row for the
// check that play makes of the target's hearing.
func SpellNeedsHearing(spellKey string) bool { return spellTypeRules[spellKey].hearing }

// SpellReadsType says the spell has a plant rule for the target's creature type (SpellTypeRule): Blight.
func SpellReadsType(spellKey string) bool { return spellTypeRules[spellKey].plant }

// IsPlant says the creature type is plant.
func IsPlant(creatureType string) bool { return creatureType == "plant" }

// BlightSaveMode is the mode of the saving throw against Blight: a plant makes it with disadvantage, any other creature as it
// would.
func BlightSaveMode(creatureType string) RollMode {
	if IsPlant(creatureType) {
		return ModeDisadvantage
	}
	return ModeNormal
}

// MaxRoll is the most dice of the sides given can give, with the bonus: what a damage that "deals maximum damage" is.
func MaxRoll(count, sides, bonus int) int {
	return count*sides + bonus
}

// NoEffectCause is what the rule of a spell says made it do nothing to a target: it picks the reason the master reads.
type NoEffectCause int

// The causes of a spell that does nothing; CauseNone is the zero value, a spell that has an effect.
const (
	CauseNone NoEffectCause = iota
	// CauseUndeadConstruct is a spell with no effect on undead or constructs (healing, Spare the Dying, Blight).
	CauseUndeadConstruct
	// CauseUndead is a spell with no effect on an undead alone (Command).
	CauseUndead
	// CauseCannotHear is a spell that needs the target to hear the caster and it cannot (Vicious Mockery).
	CauseCannotHear
)

// The master's reasons for a spell the table stops (a player reads none: RN-20).
const (
	whyUndeadConstruct = "Sem efeito em construtos e mortos-vivos"
	whyUndead          = "Sem efeito em mortos-vivos"
	whyCannotHear      = "o alvo não ouve o conjurador"
)

// Why is the one writer of the master's reason for the cause: what the rule says, and no more ("" for CauseNone).
func (c NoEffectCause) Why() string {
	switch c {
	case CauseUndeadConstruct:
		return whyUndeadConstruct
	case CauseUndead:
		return whyUndead
	case CauseCannotHear:
		return whyCannotHear
	}
	return ""
}

// TypeRule is what the target's creature type changes in a spell that saves.
type TypeRule struct {
	// NoEffect says the spell does nothing: no save, no damage.
	NoEffect bool
	// Cause says why when NoEffect is set.
	Cause NoEffectCause
	// Mode is the mode of the save for the type (normal when none) and CreatureType the type it rests on.
	Mode         RollMode
	CreatureType string
	// Plant says the damage is the most its dice can give (MaxRoll).
	Plant bool
}

// noEffectCause says why the spell does nothing to a target of the type that can or cannot hear (CauseNone when it does).
func (e spellTypeEntry) noEffectCause(creatureType string, cannotHear bool) NoEffectCause {
	switch {
	case e.noUndeadConstruct && rules.LayOnHandsNoEffect(creatureType):
		return CauseUndeadConstruct
	case e.noUndead && rules.IsUndead(creatureType):
		return CauseUndead
	case e.hearing && cannotHear:
		return CauseCannotHear
	}
	return CauseNone
}

// SpellTypeRule is the rule of the spell for a target of the type, and the one point that stops a save before the roll;
// cannotHear says the target cannot hear the caster (read only by a spell whose row says it must). A spell outside the
// table has none.
func SpellTypeRule(spellKey, creatureType string, cannotHear bool) TypeRule {
	entry, ok := spellTypeRules[spellKey]
	if !ok {
		return TypeRule{}
	}
	cause := entry.noEffectCause(creatureType, cannotHear)
	rule := TypeRule{NoEffect: cause != CauseNone, Cause: cause, CreatureType: creatureType}
	if entry.plant {
		rule.Mode, rule.Plant = BlightSaveMode(creatureType), IsPlant(creatureType)
	}
	return rule
}
