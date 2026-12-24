/** What a pick does: the words in bold, and the rest of the sentence. */
export interface Sentence {
  readonly strong: string;
  readonly rest: string;
}

/** What the sheet that moves an area without a map asks and says, for one spell (`zone-move-list.ts`). */
export interface ZoneMoveListSpec {
  /** Check boxes, or a choice of one. */
  readonly pick: 'several' | 'one';
  readonly caption: string;
  /** The row that means nobody, first in a choice of one and chosen at the start. */
  readonly none?: { readonly label: string; readonly sub: string };
  readonly note: string;
  /** The filled button's words for this pick. */
  readonly button: (names: readonly string[]) => string;
  /** What moving with this pick does; `names` are the marked combatants. */
  readonly status: (names: readonly string[]) => Sentence;
}
