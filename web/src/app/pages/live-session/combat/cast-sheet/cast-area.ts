import { computed } from '@angular/core';

import { AreaPlacement, type Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { ActionEconomy, SpellAreaShape } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { damageDice, saveAbility } from '../../../../core/combat/cast-flow';
import { AreaFlow, ownSquareOf } from '../../../../core/combat/area-flow';
import {
  type AreaListWords,
  INSIDE_WORDS,
  nearWords,
  allyWarning,
  areaRows,
  confirmLabel,
  countText,
  nobodyText,
  notPlacedReason,
  stepOneTitle,
  targetsHeadingOf,
} from '../../../../core/combat/area-text';
import type { CombatClient } from '../../../../core/combat/combat-client';
import type { CastExtras } from '../../../../core/combat/combat-client-types';
import type { AreaShape } from '../../../../core/combat/spell-area';
import { WALL_NEXT, WALL_STEPS, laysWall } from '../../../../core/combat/spell-wall';
import { wallSummary } from '../../../../core/combat/wall-summary';
import type { CastState } from './cast-state';
import { coverNoteOf } from './cast-sheet-view';

/** What the two steps say: a wall has its own words and a strip of both steps; any other area keeps one heading at a time. */
function stepWords(
  wall: boolean,
  placement: AreaPlacement,
  near: AreaListWords | null,
  targets: { readonly keepsArea: boolean; readonly areaShape: SpellAreaShape } | undefined,
) {
  const title = stepOneTitle(placement, !!targets?.keepsArea, targets?.areaShape);
  if (near && placement === AreaPlacement.POINT) {
    return {
      one: title,
      two: near.stepTwo,
      all: [title, near.stepTwo] as readonly string[],
      next: confirmLabel(placement),
      notPlaced: notPlacedReason(placement),
    };
  }
  if (wall) {
    return {
      one: WALL_STEPS[0],
      two: WALL_STEPS[1],
      all: WALL_STEPS,
      next: WALL_NEXT,
      notPlaced: 'Toque no mapa para marcar onde a muralha fica.',
    };
  }
  return {
    one: title,
    two: 'Quem está na área',
    all: [] as readonly string[],
    next: placement === AreaPlacement.CASTER ? 'Ver quem está na área' : confirmLabel(placement),
    notPlaced: notPlacedReason(placement),
  };
}

/** The area of a spell placed on the map (PM-02a, PM-02b): where it goes, who is inside and what the sheet says about it. */
export class CastArea {
  /** How the spell's area is placed: only on a map with a grid; without one every area spell keeps its list. */
  readonly placement: AreaPlacement;
  /** The two steps of the area, for a placed area spell; `null` for any other cast. */
  readonly flow: AreaFlow | null;
  readonly shape: AreaShape;
  readonly stepOne: string;
  /** The second step's title: "Quem está nela" for a wall, "Quem está na área" for any other area. */
  readonly stepTwo: string;
  /** Every step's title, for the wall's strip of two steps; empty for the other areas, which show one heading at a time. */
  readonly steps: readonly string[];
  readonly confirmText: string;
  readonly notPlaced: string;
  /** Why the step's button is off: nothing placed yet, or (a wall) no side picked. */
  readonly notReady = computed(() =>
    this.flow?.wall() && this.flow.placed() ? 'Escolha o lado que queima.' : this.notPlaced,
  );
  /** The line over the buttons once the place is picked: how many the reader sees in the area. */
  readonly seenLine = computed(() => {
    const n = this.flow?.preview()?.targets.length;
    if (n === undefined) {
      return 'Vendo quem está na área…';
    }
    return n
      ? `Você vê ${n} ${n === 1 ? 'criatura' : 'criaturas'} na área.`
      : 'Você não vê ninguém na área.';
  });
  /** The ring's card under its controls, from the server's preview; not while a newer one is on its way. */
  readonly summary = computed(() =>
    this.flow?.loading()
      ? null
      : wallSummary(
          this.flow?.wall() ?? null,
          this.flow?.preview() ?? null,
          saveAbility(this.s.details()),
        ),
  );
  readonly combatants = computed<readonly Combatant[]>(
    () => this.s.data.state.encounter()?.combatants ?? [],
  );
  private readonly casterLabel = computed(
    () => this.combatants().find((c) => c.id === this.s.data.casterId)?.label ?? '',
  );
  /** The cast lays a zone and hits nobody (Spirit Guardians): a neutral note, and no warning or cover. */
  readonly hitsNobody: boolean;
  /** How far from the area a creature is near it (Flaming Sphere); 0 for any other spell. */
  readonly nearFt: number;
  /** The words of the list, the sphere's own when it has squares near it. */
  readonly words: AreaListWords;
  /** The note is drawn at step 2 alone. */
  readonly noted = computed(() => this.hitsNobody && this.flow?.step() === 'list');
  /** Where nothing is placed (no map) there are no steps: the note goes with the list. */
  readonly listNoted = computed(() => this.hitsNobody && !this.flow);
  readonly rows = computed(() => {
    const p = this.flow?.preview();
    return p
      ? areaRows(
          p.targets,
          p.coverCounts,
          saveAbility(this.s.details()),
          this.placement,
          this.hitsNobody,
          this.nearFt,
        )
      : [];
  });
  readonly count = computed(() => countText(this.flow?.preview()?.targets ?? []));
  readonly warning = computed(() => {
    const p = this.flow?.preview();
    return p && !this.hitsNobody
      ? allyWarning(p.targets, this.s.data.name, this.casterLabel())
      : null;
  });
  /** "Ninguém que você vê está na área." (on the map) or "Ninguém está marcado." (the list), with what it spends. */
  readonly nobodyLine = computed(() =>
    nobodyText(
      !!this.flow,
      this.s.data.level > 0 && !this.s.viaGrant() ? this.s.slotLevel() : 0,
      this.s.data.economy === ActionEconomy.BONUS_ACTION,
      !!this.s.data.release,
    ),
  );
  /** The dice of the burning side at the slot ("5d8"), for the wall's note. */
  readonly dice = computed(() =>
    damageDice(this.s.details(), this.s.data.level > 0 ? this.s.slotLevel() : 0),
  );
  readonly coverNote = computed(() =>
    this.hitsNobody ? '' : coverNoteOf(this.flow?.preview(), this.s.data.name),
  );
  /** The area waits for the caster's "Conjurar mesmo assim" (nobody in it) before the cast can be sent. */
  readonly asks = computed(
    () => !!this.flow && !this.nearFt && this.flow.nobody() && !this.flow.nobodyAccepted(),
  );

  constructor(
    private readonly s: CastState,
    api: CombatClient,
  ) {
    const { data } = s;
    this.hitsNobody = !!data.targets?.castHitsNobody;
    this.nearFt = data.targets?.nearFt ?? 0;
    const near = nearWords(this.nearFt);
    this.words = near ?? { ...INSIDE_WORDS, targetsHeading: targetsHeadingOf(data.targets) };
    this.placement = data.map && data.targets ? data.targets.placement : AreaPlacement.UNSPECIFIED;
    this.flow =
      this.placement === AreaPlacement.UNSPECIFIED
        ? null
        : new AreaFlow(
            this.placement,
            (area, wall) =>
              api.casts.previewSpellArea(
                data.campaignId,
                data.encounterId,
                data.casterId,
                data.spellKey,
                this.slotRef(),
                area,
                ...(data.grant || wall ? [data.grant?.sourceKey ?? ''] : []),
                ...(wall ? [wall] : []),
              ),
            laysWall(data.spellKey),
            ownSquareOf(
              data.targets,
              this.combatants().find((c) => c.id === data.casterId),
            ),
            (id) => this.combatants().find((c) => c.id === id)?.label,
          );
    this.shape = {
      shape: data.targets?.areaShape ?? SpellAreaShape.UNSPECIFIED,
      sizeFt: data.targets?.areaSizeFt ?? 0,
      widthFt: data.targets?.areaWidthFt ?? 0,
    };
    const words = stepWords(!!this.flow?.wall(), this.placement, near, data.targets);
    this.stepOne = words.one;
    this.stepTwo = words.two;
    this.steps = words.all;
    this.confirmText = words.next;
    this.notPlaced = words.notPlaced;
  }

  /** What the cast carries for a placed area: the area, and the wall of a spell that lays one. */
  extras(): CastExtras {
    const wall = this.flow?.wall();
    return this.flow ? { area: this.flow.choice(), ...(wall ? { wall } : {}) } : {};
  }

  /** The slot of the cast, as the requests take it. */
  slotRef(): { level: number; pact: boolean } | null {
    const slot = this.s.slot();
    return this.s.data.level > 0 && slot ? { level: slot.level, pact: slot.pact } : null;
  }
}
