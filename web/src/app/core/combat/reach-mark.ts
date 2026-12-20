/**
 * The mark "beyond reach" of a cast without a map (#1475, SRD 5.1, Spellcasting, Range): where no map says how far a target is,
 * the player says it for each target of a ranged or touch spell that makes no attack roll. The server reads it only where the
 * distance is unknown and refuses the cast for a target marked beyond (TARGET_OUT_OF_REACH).
 */

/** The spell's range, for the words of the mark: Touch says "a mais de 1,5 m"; `null` asks nothing. */
export type ReachAsk = 'touch' | 'ranged' | null;

/** Touch spell made Distant: 30 ft, 9 m (SRD 5.1, Metamagic, Distant Spell). */
const DISTANT_TOUCH_WORDS = 'A mais de 9 m';

/** The two choices of one target's mark: the default, within reach, and beyond it. With Distant Spell (`distant`) the reach is
 * the doubled one: a touch spell says 9 m; a ranged spell keeps "Além do alcance", which is the cast's own reach. */
export function reachChoices(
  ask: 'touch' | 'ranged',
  distant = false,
): { value: boolean; label: string }[] {
  const touch = distant ? DISTANT_TOUCH_WORDS : 'A mais de 1,5 m';
  return [
    { value: false, label: 'Ao alcance' },
    { value: true, label: ask === 'touch' ? touch : 'Além do alcance' },
  ];
}

/** The name of a target's mark group. */
export function reachLabel(name: string): string {
  return `Distância de ${name}`;
}

/** The ids marked beyond reach after a target's mark changes. */
export function withMark(marks: readonly string[], id: string, beyond: boolean): string[] {
  const rest = marks.filter((m) => m !== id);
  return beyond ? [...rest, id] : rest;
}
