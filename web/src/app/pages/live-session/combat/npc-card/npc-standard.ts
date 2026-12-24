import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant, Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { ActionOption, TurnOptions } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import { reasonText } from '../../../../core/combat/combat-options';
import type { CombatState } from '../../../../core/combat/combat-state';
import { MasterRows } from '../../../../core/combat/master-warns';
import { RULE_CANCELLED } from '../../../../core/combat/rule-warning';
import { Fold } from '../../../../shared/fold/fold';
import { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import { actionName, takeWarned } from '../combat-take';
import { NpcCardMemory } from './npc-card-memory';

let nextId = 0;

/** The five standard actions of the card, in the board's order and words. */
const ACTIONS = [
  {
    key: 'standard:dash',
    id: 'dash',
    name: 'Disparada',
    icon: 'directions_run',
    line: 'dobra o movimento do turno',
  },
  {
    key: 'standard:disengage',
    id: 'disengage',
    name: 'Desengajar',
    icon: 'logout',
    line: 'sai de perto sem provocar ataque',
  },
  {
    key: 'standard:dodge',
    id: 'dodge',
    name: 'Esquivar',
    icon: 'shield',
    line: 'atacá-lo tem desvantagem',
  },
  {
    key: 'standard:help',
    id: 'help',
    name: 'Ajudar',
    icon: 'handshake',
    line: 'vantagem para um aliado',
  },
  {
    key: 'standard:hide',
    id: 'hide',
    name: 'Esconder-se',
    icon: 'visibility_off',
    line: 'Furtividade contra Percepção passiva',
  },
] as const;

/** These open the players' sheets; the others spend the action at once. */
const SHEETS: ReadonlySet<string> = new Set(['standard:help', 'standard:hide']);

/**
 * "Ações padrão" on the NPC's card: folded, open by itself for an NPC with no attack, and kept as the master left it for that
 * creature in the fight. A spent action is a rule he may go past; a creature that cannot act has the buttons off, in the tab order.
 */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-npc-standard',
  imports: [Fold, MatButtonModule, MatIconModule],
  styleUrl: './npc-standard.scss',
  template: `
    <app-fold
      appearance="row"
      icon="bolt"
      title="Ações padrão"
      [open]="open()"
      (openChange)="remember($event)"
    >
      @if (!open()) {
        <span foldNote>Disparada, Desengajar, Esquivar…</span>
      }
      @if (why(); as w) {
        <p class="std__why" [class.std__why--warn]="w.icon === 'gavel'" [id]="uid + 'why'">
          <mat-icon aria-hidden="true">{{ w.icon }}</mat-icon><span>{{ w.text }}</span>
        </p>
      }
      <div class="std" role="group" aria-label="Ações padrão">
        @for (a of actions(); track a.key) {
          <div class="std__cell">
            <button
              matButton="outlined"
              type="button"
              class="std__btn"
              [class.mr-button--off]="!a.usable"
              [class.std__btn--off]="!a.usable"
              [attr.aria-describedby]="(why() ? uid + 'why ' : '') + uid + a.id"
              [disabled]="!a.usable || busy() || turnBusy()"
              disabledInteractive
              (click)="a.usable && press(a.key)"
            >
              <mat-icon aria-hidden="true">{{ a.icon }}</mat-icon><span class="std__name">{{ a.name }}</span>
            </button>
            <small [id]="uid + a.id">{{ a.line }}</small>
          </div>
        }
      </div>
      @if (error()) {
        <div class="mr-notice mr-notice--danger" role="alert">
          <mat-icon aria-hidden="true">error</mat-icon>
          <p>{{ error() }}</p>
        </div>
      }
    </app-fold>
  `,
})
export class NpcStandard {
  private readonly api = inject(CombatClient);
  private readonly warning = inject(MasterWarning);
  private readonly memory = inject(NpcCardMemory);
  private readonly past = new MasterRows(
    () => true,
    () => '',
  );

  readonly campaignId = input.required<string>();
  readonly encounter = input.required<Encounter>();
  readonly subject = input.required<Combatant>();
  readonly state = input.required<CombatState>();
  /** The NPC's turn options. */
  readonly turn = input<TurnOptions | undefined>(undefined);
  /** What the card remembers for this combatant in this combat. */
  readonly memoryKey = input.required<string>();
  /** The card has no attack to show. */
  readonly noAttack = input(false);
  readonly turnBusy = input(false);
  /** "Ajudar" or "Esconder-se": the page opens the sheet, with the NPC as the actor. */
  readonly sheet = output<string>();

  protected readonly uid = `std-${nextId++}-`;
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly open = computed(
    () => this.memory.read(this.memoryKey()).std ?? (!!this.turn() && this.noAttack()),
  );

  private readonly options = computed(() => {
    const byKey = new Map<string, ActionOption>(
      (this.turn()?.standardActions ?? []).map((o) => [o.action?.key ?? '', o]),
    );
    return ACTIONS.flatMap((a) => {
      const option = byKey.get(a.key);
      return option ? [{ ...a, option }] : [];
    });
  });
  protected readonly actions = computed(() =>
    this.options().map((a) => ({ ...a, usable: this.past.usable(a.option) })),
  );
  /** The one line above the grid: why the buttons are off, else that the app warns before the spent action. */
  protected readonly why = computed(() => {
    const off = this.actions().find((a) => !a.usable);
    if (off) {
      return { icon: 'block', text: reasonText(off.option.reason, true) };
    }
    return this.actions().some((a) => !a.option.enabled)
      ? { icon: 'gavel', text: 'Ação já usada. O app avisa antes de usar.' }
      : null;
  });

  protected remember(std: boolean): void {
    this.memory.write(this.memoryKey(), { std });
  }

  protected async press(key: string): Promise<void> {
    if (this.busy() || this.turnBusy()) {
      return;
    }
    if (SHEETS.has(key)) {
      this.sheet.emit(key);
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const res = await takeWarned(
        this.warning,
        this.api.turn,
        this.encounter(),
        actionName(this.turn(), key),
        [this.campaignId(), this.encounter().id, this.subject().id, key],
      );
      if (res !== RULE_CANCELLED) {
        this.state().apply(res);
      }
    } catch (err) {
      this.error.set(combatErrorMessage(err, 'usar a ação'));
    } finally {
      this.busy.set(false);
    }
  }
}
