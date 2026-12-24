import { computed } from '@angular/core';

import { DiceMode } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { withDistance } from '../../../../core/combat/reach-mark';
import { d20Count, modeStatus, modeWord, orNormal } from '../../../../core/combat/roll-mode';
import type { FavorSpend } from '../../../../core/play/favor-spend';
import type { RollField } from '../../../../shared/multi-roll/multi-roll';
import type { CastChoices, CastHooks } from './cast-choices';
import type { CastState } from './cast-state';
import { type RayMode, diceText } from './ray-mode';

/** The two d20 a spell attack with advantage or disadvantage asks for, typed. */
export const D20_FIELDS: readonly RollField[] = [
  { key: 'd20-1', label: 'Primeiro d20', min: 1, max: 20 },
  { key: 'd20-2', label: 'Segundo d20', min: 1, max: 20 },
];

/** The roll mode of a spell attack's d20: what the targets suggest, what the caster picks. */
export class CastMode {
  readonly approval: 'free' | 'blocked';
  /** The targets chosen for a spell attack, with the circumstances of each. */
  private readonly attacked = computed(() =>
    this.choices
      .far()
      .targets.filter((t) => this.choices.modeTargets().includes(t.combatantId))
      // Without a map the circumstances are those of the distance on the screen.
      .map((t) => withDistance(t, this.choices.distanceRows().get(t.combatantId)?.value)),
  );
  /** The targets suggest different modes: the pick, if any, counts for all of them. */
  readonly mixed = computed(
    () => new Set(this.attacked().map((t) => orNormal(t.rollMode))).size > 1,
  );
  readonly suggested = computed(() => orNormal(this.attacked()[0]?.rollMode ?? RollMode.NORMAL));
  readonly sources = computed(() =>
    this.attacked().length === 1 ? this.attacked()[0].sources : [],
  );
  readonly chosen = computed(() => this.fav.mode() ?? this.s.picked() ?? this.suggested());
  private readonly state = computed(() =>
    this.fav.mode() !== null || (this.mixed() && this.s.picked() === null)
      ? 'ready'
      : modeStatus(this.approval, this.suggested(), this.chosen(), this.s.reason(), null),
  );
  /** The d20 of the attack may be rolled: the mode is settled. */
  readonly ready = computed(() => this.state() === 'ready');
  readonly faceCount = computed(() => d20Count(this.chosen()));
  readonly combine = computed(() => (this.chosen() === RollMode.DISADVANTAGE ? 'lower' : 'higher'));
  /** How many attack rolls the cast makes: a spell's rays, else one for each target. */
  private readonly attackRolls = computed(() =>
    this.choices.rule().kind === 'darts' ? this.choices.dartsTotal() : this.choices.aimed().length,
  );
  /** The d20 of a spell attack may be typed only when the cast makes a single attack roll (the server). */
  readonly canType = computed(
    () =>
      this.s.data.diceMode !== DiceMode.APP &&
      (this.choices.kind() !== 'attack' || this.attackRolls() <= 1),
  );

  /** A spell attack at more than one creature, without a map: each target's own mode, sources and dice, from its entry. */
  readonly perTarget = computed(() => {
    const found = new Map<string, RayMode>();
    const rows = this.choices.distanceRows();
    const aimed = this.attacked().filter((t) => rows.has(t.combatantId));
    if (aimed.length < 2) {
      return found;
    }
    for (const t of aimed) {
      const suggested = orNormal(t.rollMode);
      const rolled = this.fav.mode() ?? this.s.picked() ?? suggested;
      const rays = this.s.dealt().get(t.combatantId) ?? 1;
      found.set(t.combatantId, {
        word: modeWord(rolled),
        suggested: rolled === suggested,
        suggestedWord: modeWord(suggested),
        dice: diceText(rolled, rays),
        sources: t.sources,
      });
    }
    return found;
  });

  constructor(
    private readonly s: CastState,
    private readonly choices: CastChoices,
    private readonly hooks: CastHooks,
    private readonly fav: FavorSpend,
  ) {
    this.approval = s.data.master ? 'free' : 'blocked';
  }

  set(mode: RollMode): void {
    this.s.picked.set(mode);
    this.hooks.newCast();
  }
}
