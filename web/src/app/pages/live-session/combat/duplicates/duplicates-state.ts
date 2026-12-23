import {
  ElementRef,
  Injector,
  type Signal,
  afterNextRender,
  computed,
  inject,
  signal,
} from '@angular/core';
import { untracked } from '@angular/core';

import type { TargetInReach } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import { duplicateField, isDuplicateRefusal } from '../../../../core/combat/duplicates';
import type { ExtraDieField } from '../../../../core/effects/effects';

/** The duplicates a target has, as its row says them. */
export interface Met {
  readonly id: string;
  readonly label: string;
  readonly count: number;
  readonly from: number;
}

/** The duplicates of the row of a target; `null` when it has none, or the caller may not read the effect. */
export function metOf(t: TargetInReach | undefined): Met | null {
  return t && t.duplicates > 0
    ? { id: t.combatantId, label: t.label, count: t.duplicates, from: t.duplicateFrom }
    : null;
}

/** Who attacks, to read its targets again. */
export interface Attacking {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly attackerId: string;
}

/** The rows of an attack's (`attackKey`) or a spell's (`spellKey`) targets as the server says them now. */
export async function targetsNow(
  api: CombatClient,
  who: Attacking,
  list: { readonly attackKey?: string; readonly spellKey?: string },
): Promise<readonly TargetInReach[] | undefined> {
  const res = await api.moves.turnOptions(who.campaignId, who.encounterId, who.attackerId);
  return list.spellKey
    ? res.spellTargets.find((t) => t.spellKey === list.spellKey)?.targets
    : res.attackTargets.find((t) => t.attackKey === list.attackKey)?.targets;
}

let nextId = 0;

/**
 * The duplicates' d20 of one screen that rolls an attack (the attack sheet, the cast sheet, the NPC card): what the
 * target's row says, the face typed, and what a refusal taught a screen that was older than the combat. Made in the
 * screen's field initializer.
 */
export class DuplicatesState {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  /** The id of the notice; the roll buttons and the field point to it. */
  readonly noteId = `duplicates-${nextId++}`;
  /** The face typed, as `ExtraDice` gives it. */
  readonly faces = signal<readonly (number | null)[]>([]);
  /** The target the server refused a typed roll of: the field stays, with or without the notice's numbers. */
  private readonly refused = signal('');
  /** The row read again after the refusal. */
  private readonly fresh = signal<Met | null>(null);

  private readonly pair: () => boolean;
  readonly met: Signal<Met | null>;
  /** A typed roll on this target asks for the duplicates' d20. */
  readonly asks: Signal<boolean>;

  /** The dice are typed now: the duplicates' d20 is asked then. */
  readonly typing: Signal<boolean>;
  /** The total waits for this die, or for what else the screen still misses. */
  readonly waits: Signal<boolean>;

  constructor(screen: {
    readonly target: () => string | null;
    readonly row: () => TargetInReach | undefined;
    readonly typing: () => boolean;
    readonly pair?: () => boolean;
    readonly alsoWaits?: () => boolean;
  }) {
    const { target, row } = screen;
    this.pair = screen.pair ?? (() => false);
    this.typing = computed(screen.typing);
    this.waits = computed(
      () =>
        (screen.alsoWaits?.() ?? false) || (this.typing() && this.asks() && this.face() === null),
    );
    this.met = computed(() => {
      const fresh = this.fresh();
      return fresh && fresh.id === target() ? fresh : metOf(row());
    });
    this.asks = computed(() => this.met() !== null || (!!target() && this.refused() === target()));
  }

  readonly fields = computed<readonly ExtraDieField[]>(() => [duplicateField(this.pair())]);
  readonly describedBy = computed(() => (this.met() ? this.noteId : ''));
  /** "Digitar o resultado" with a die before the attack's: the notice comes to the top and its field takes the focus. */
  readonly leadIn = computed(() => (this.asks() ? this.lead : null));

  private readonly lead = (): void => {
    this.host.querySelector('app-duplicates-notice')?.scrollIntoView?.({ block: 'start' });
    this.field()?.focus({ preventScroll: true });
  };

  private field(): HTMLInputElement | null {
    return this.host.querySelector<HTMLInputElement>('[data-duplicate] input');
  }

  /** The face typed; `null` while it is missing. */
  face(): number | null {
    return this.faces()[0] ?? null;
  }

  /** What a roll sends: 0 for the app's dice or a target that asks nothing; `null` while the face is missing. */
  take(typed: boolean): number | null {
    return typed && untracked(this.asks) ? this.face() : 0;
  }

  /** Reads a refusal. When it is the duplicates' one: the field appears with the focus, and the target's row is read
   * again. */
  async refuse(
    err: unknown,
    target: string,
    reread: () => Promise<readonly TargetInReach[] | undefined>,
  ): Promise<void> {
    if (!isDuplicateRefusal(err)) {
      return;
    }
    this.refused.set(target);
    try {
      const row = (await reread())?.find((t) => t.combatantId === target);
      this.fresh.set(metOf(row));
    } catch {
      // The field is there without the notice's numbers.
    }
    afterNextRender(() => this.field()?.focus(), { injector: this.injector });
  }
}
