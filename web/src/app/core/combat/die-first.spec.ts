// Which questions wait for a held weapon die of the player's character: the ones that need a d20 of its own.
import { ReactionKind, ReadiedKind } from '../../../gen/meurpg/play/v1/combat_pb';
import { needsOwnD20 } from './die-first';

/** Every reaction kind the web knows, and whether its question asks a d20 of the character. */
const table: readonly (readonly [ReactionKind, boolean])[] = [
  [ReactionKind.UNSPECIFIED, false],
  [ReactionKind.SHIELD, false],
  [ReactionKind.UNCANNY_DODGE, false],
  [ReactionKind.HELLISH_REBUKE, false],
  [ReactionKind.COUNTERSPELL, false],
  [ReactionKind.CUTTING_WORDS, false],
  [ReactionKind.DEFLECT_MISSILES, false],
  [ReactionKind.FEATHER_FALL, false],
  [ReactionKind.OPPORTUNITY, true],
  [ReactionKind.HIDDEN_REVEAL, false],
  [ReactionKind.CONCENTRATION_SAVE, true],
  [ReactionKind.MASTER_CHECK, false],
  [ReactionKind.CONTEST, false],
  [ReactionKind.EFFECT_SAVE, true],
  [ReactionKind.MANEUVER_REDUCE, false],
  [ReactionKind.PROTECTION, false],
  [ReactionKind.LEGENDARY_RESISTANCE, false],
  [ReactionKind.PARRY, false],
  [ReactionKind.SLOW_FALL, false],
  [ReactionKind.READIED, true],
  [ReactionKind.DISMOUNT, false],
  [ReactionKind.FEATURE, false],
];

describe('needsOwnD20', () => {
  it('has a row for every reaction kind', () => {
    const known = Object.values(ReactionKind).filter((v) => typeof v === 'number');
    expect(table.map(([kind]) => kind).sort((a, b) => a - b)).toEqual(
      known.sort((a, b) => (a as number) - (b as number)),
    );
  });

  it.each(table)('kind %s: %s', (kind, needs) => {
    expect(needsOwnD20(kind)).toBe(needs);
  });

  it.each([
    [ReadiedKind.ATTACK, false, true],
    [ReadiedKind.SPELL, true, true],
    [ReadiedKind.SPELL, false, false],
    [ReadiedKind.MOVE, false, false],
    [ReadiedKind.OTHER, false, false],
  ])('a readied action of kind %s, a spell attack %s: %s', (kind, hits, needs) => {
    expect(needsOwnD20(ReactionKind.READIED, kind, hits)).toBe(needs);
  });
});
