package apiwords

import playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"

// ActedForPlayerKinds are the lines of what a character does on its turn: when the master's hand
// made one for a player's character, the line says so (his corrections of hit points, conditions
// and the like are the master's own tools, not an act for the character).
var ActedForPlayerKinds = map[playv1.CombatLogKind]bool{
	playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK:                  true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_SPELL_CAST:              true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_DEATH_SAVE:              true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_MOVED:                   true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ACTION:                  true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_GEAR_SWAPPED:            true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ACTION_READIED:          true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ITEM_CHARGE_SPENT:       true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ITEM_LAST_CHARGE_ROLLED: true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_AMMUNITION_SPENT:        true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_CONSUMABLE_USED:         true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_FEATURE_USED:            true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_RESOURCE:                true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_WILD_SHAPE:              true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_TURN_PART_ENDED:         true,
}
