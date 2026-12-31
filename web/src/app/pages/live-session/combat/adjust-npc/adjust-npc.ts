import {
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import {
  type Combatant,
  type Encounter,
  EncounterStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { type HpAdjust } from '../../../../core/combat/combat-client-types';
import { ActionKey } from '../../../../core/connect/idempotency';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import type { CombatState } from '../../../../core/combat/combat-state';
import { isDead, isPlayer } from '../../../../core/combat/combat-view';
import { ownPool } from '../../../../core/combat/form-pool';
import { focusWithRing } from '../../../../core/creatures/focus-ring';
import type { VitalsVm } from '../../../../core/play/live-session.types';
import { ConcentrationLine } from '../../concentration-line/concentration-line';
import {
  type ConcentrationLineData,
  askDamage,
} from '../../concentration-line/concentration-line.types';
import { VitalsStepper } from '../../vitals-stepper/vitals-stepper';
import { injectSheet } from '../../../../shared/sheet/sheet-host';
import {
  type AdjustMode,
  type AdjustPools,
  afterLine,
  fullGroups,
  nowLine,
  ofBeast,
} from './adjust-words';

export interface AdjustNpcData {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly combatant: Combatant;
  readonly state: CombatState;
  /** A player's character: its vitals. */
  readonly vitals?: VitalsVm;
}

/** What a player's character brings to its "Dano/Cura". */
export interface AdjustFull {
  readonly vitals?: VitalsVm;
  readonly openFull: () => void;
}

const MODES: readonly { value: AdjustMode; label: string }[] = [
  { value: 'damage', label: 'Dano' },
  { value: 'heal', label: 'Cura' },
  { value: 'exact', label: 'Valor exato' },
];

/** What "Dano/Cura" may type: 0 to 9.999 (the server's limit), and temporary
 * hit points from 0 to 999. */
export const MAX_AMOUNT = 9999;
export const MAX_TEMPORARY = 999;

/**
 * "Dano/Cura" on an NPC or a player's character (MR-012, E5-05's "Ajustar"): the master's hand on its
 * hit points (the beast's, for a druid in a Wild Shape form). One of damage, heal or an exact value, and, apart or together,
 * new temporary hit points; the line under says what the PV will be. A
 * defeated NPC healed above 0 comes back into the turn (the server does it).
 * One idempotency key per set of numbers: a retry after a failure repeats it.
 * When the answer brings a concentration DC the sheet stays, with what was saved, the concentration line and
 * "Fechar" (#1627). A character's sheet ends with the way to "Ajustar".
 */
@Component({
  selector: 'app-adjust-npc',
  imports: [ConcentrationLine, MatButtonModule, MatIconModule, VitalsStepper],
  templateUrl: './adjust-npc.html',
  styleUrl: './adjust-npc.scss',
})
export class AdjustNpc {
  private readonly api = inject(CombatClient);
  /** Closes with whether something was saved, or `'full'`: who opened it opens "Ajustar". */
  private readonly sheet = injectSheet<AdjustNpcData, boolean | 'full'>();
  protected readonly data = this.sheet.data;
  protected readonly inSheet = this.sheet.inSheet;
  protected readonly c = this.data.combatant;
  private readonly injector = inject(Injector);
  private readonly title = viewChild<ElementRef<HTMLElement>>('title');
  /** The combatant as the combat has it now: the numbers move while the sheet is open. */
  private readonly current = computed(
    () => this.data.state.encounter()?.combatants.find((x) => x.id === this.c.id) ?? this.c,
  );
  private readonly character = isPlayer(this.c);
  protected readonly beast = computed<AdjustPools['beast']>(() => {
    const now = this.current();
    const current = now.wildShapeHitPointsCurrent;
    const max = now.wildShapeHitPointsMax;
    return this.character && current !== undefined && max !== undefined
      ? { current, max, name: now.wildShapeBeastNamePt || 'Forma animal' }
      : null;
  });
  private readonly own = computed(
    () =>
      ownPool(this.current()) ?? {
        current: this.current().hitPointsCurrent ?? 0,
        max: this.current().hitPointsMax ?? 0,
      },
  );
  /** The pool a number is typed for: the beast's in a form. */
  protected readonly hp = computed(() => (this.beast() ?? this.own()).current);
  protected readonly max = computed(() => (this.beast() ?? this.own()).max);
  protected readonly temp0 = computed(() => this.current().hitPointsTemporary ?? 0);
  protected readonly modes = MODES;
  protected readonly maxAmount = MAX_AMOUNT;
  protected readonly maxTemporary = MAX_TEMPORARY;
  protected readonly rest =
    this.character && this.data.vitals ? fullGroups(this.data.vitals) : null;

  protected readonly mode = signal<AdjustMode>('damage');
  protected readonly amount = signal(0);
  protected readonly temporary = signal(this.c.hitPointsTemporary ?? 0);
  protected readonly busy = signal(false);
  /** The concentration line's button is in the air. */
  protected readonly lineBusy = signal(false);
  /** Why the line's button was refused. */
  protected readonly refusal = signal('');
  /** Set once saved with a concentration to say: the sheet stays in its saved state. */
  protected readonly line = signal<ConcentrationLineData | null>(null);
  protected readonly error = signal('');
  private readonly key = new ActionKey();

  protected readonly amountMax = computed(() =>
    this.mode() === 'exact' ? this.max() : MAX_AMOUNT,
  );
  protected readonly amountLabel = computed(() => {
    const beast = this.beast();
    const exact = beast ? `PV exatos ${ofBeast(beast.name)}` : 'PV exatos';
    return { damage: 'Dano sofrido', heal: 'PV curados', exact }[this.mode()];
  });
  protected readonly hint = computed(() => {
    const beast = this.beast();
    if (this.mode() === 'exact') {
      return `máximo ${this.max()}${beast ? ', 0 encerra a forma' : ''}`;
    }
    return beast && this.mode() === 'damage' ? `sai ${ofBeast(beast.name)} primeiro` : 'até 9.999';
  });
  protected readonly valid = computed(() => {
    const whole = (n: number, max: number) => Number.isInteger(n) && n >= 0 && n <= max;
    return whole(this.amount(), this.amountMax()) && whole(this.temporary(), MAX_TEMPORARY);
  });
  /** What the call sends: only what changes the NPC. `null`: nothing to change. */
  protected readonly adjust = computed<HpAdjust | null>(() => {
    const kind = this.mode();
    const change =
      kind === 'exact'
        ? this.amount() === this.hp()
          ? undefined
          : { kind, value: this.amount() }
        : this.amount() > 0
          ? { kind, value: this.amount() }
          : undefined;
    const temporary = this.temporary() !== this.temp0() ? this.temporary() : undefined;
    return change || temporary !== undefined ? { change, temporary } : null;
  });
  private readonly pools = computed<AdjustPools>(() => ({
    label: this.c.label,
    character: this.character,
    dead: this.character && isDead(this.current()),
    own: this.own(),
    beast: this.beast(),
    temporary: this.temp0(),
  }));
  protected readonly preview = computed(() =>
    !this.line() && this.adjust()?.change
      ? afterLine(this.pools(), {
          mode: this.mode(),
          amount: this.amount(),
          temporary: this.temporary(),
        })
      : nowLine(this.pools()),
  );

  protected readonly amountStep = (step: number) => (step < 0 ? `Tirar ${-step}` : `Somar ${step}`);
  protected readonly tempStep = (step: number) =>
    step < 0 ? 'Tirar 1 PV temporário' : 'Somar 1 PV temporário';

  constructor() {
    // A request in the air cannot be dismissed (Esc, the backdrop, ✕, Cancelar): its answer is always shown.
    effect(() => this.sheet.lock(this.busy() || this.lineBusy()));
  }

  protected async save(): Promise<void> {
    const adjust = this.adjust();
    if (this.busy() || !this.valid()) {
      return;
    }
    if (!adjust) {
      this.sheet.close(false);
      return;
    }
    // New numbers are a new correction; the same numbers again are a retry.
    const key = this.key.keyFor([this.c.id, adjust]);
    this.busy.set(true);
    this.error.set('');
    const before = this.current();
    try {
      const answer = await this.api.combatants.adjustHitPoints(
        this.data.campaignId,
        this.data.encounterId,
        this.c.id,
        adjust,
        key,
      );
      this.data.state.apply(answer.encounter);
      const line = this.concentrationLine(
        before,
        answer.encounter,
        answer.concentrationDc,
        adjust.change,
      );
      if (!line) {
        this.sheet.close(true);
        return;
      }
      this.line.set(line);
      this.focusTitle();
    } catch (err) {
      this.error.set(combatErrorMessage(err, 'ajustar os PV'));
    } finally {
      this.busy.set(false);
    }
  }

  private concentrationLine(
    before: Combatant,
    encounter: Encounter,
    dc: number,
    change: HpAdjust['change'],
  ): ConcentrationLineData | null {
    const now = encounter.combatants.find((x) => x.id === before.id);
    // A damage to a character in a running combat opens the save's window on the server: the sheet asks no second one.
    const opened =
      this.character && change?.kind === 'damage' && encounter.status === EncounterStatus.ACTIVE;
    if (dc <= 0 || !now?.concentrationSpell || opened) {
      return null;
    }
    // As the server counts the master's hand: a damage is its amount; anything else, what each pool fell.
    const fell = (was = 0, is = 0) => Math.max(was - is, 0);
    const lost =
      change?.kind === 'damage'
        ? change.value
        : fell(before.hitPointsCurrent, now.hitPointsCurrent) +
          fell(before.hitPointsTemporary, now.hitPointsTemporary);
    return {
      name: now.label,
      spell: now.concentrationSpellNamePt || 'uma magia',
      dc,
      target: {
        mode: isPlayer(now) ? 'character' : 'creature',
        campaignId: this.data.campaignId,
        encounterId: this.data.encounterId,
        combatantId: now.id,
        damage: askDamage(lost, dc),
        state: this.data.state,
      },
    };
  }

  /** "Ajustar": this sheet closes, nothing typed is saved, and who opened it opens the full one. */
  protected openFull(): void {
    if (!this.busy()) {
      this.sheet.close('full');
    }
  }

  /** The title, never "Fechar": a stray Enter closes nothing. */
  protected focusTitle(): void {
    afterNextRender(() => focusWithRing(this.title()?.nativeElement), { injector: this.injector });
  }

  protected close(): void {
    if (this.busy() || this.lineBusy()) {
      return;
    }
    this.sheet.close(this.line() !== null);
  }
}
