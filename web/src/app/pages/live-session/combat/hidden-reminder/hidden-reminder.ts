import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injectable,
  afterNextRender,
  afterRenderEffect,
  computed,
  inject,
  input,
  linkedSignal,
  signal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import type { CombatState } from '../../../../core/combat/combat-state';
import { turnOf } from '../../../../core/combat/turn-options-state';
import { article } from '../../../../core/format/article';
import { upFirst } from '../../../../core/format/text';

/** The "Manter escondido" answers, one for a turn, in the page's memory: they outlast the sheet. */
@Injectable({ providedIn: 'root' })
export class HiddenKept {
  readonly keys = signal<ReadonlySet<string>>(new Set());
  /** The turn of the last answer (`turnOf`): a reminder drawn again goes on from it. */
  turn = '';
}

const RESULTS = 'app-attack-result, app-cast-result, app-npc-result';
const HEADS = '.res__head, .res__d20, .last, .sentence, .tg__head, .part';

/** Under the result of a hidden creature's attack (#1916). Takes no focus on arriving; when it goes with the focus inside, the result's head takes it. */
@Component({
  selector: 'app-hidden-reminder',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  template: `
    @if (error()) {
      <div class="mr-notice mr-notice--danger" role="alert">
        <mat-icon aria-hidden="true">error</mat-icon>
        <p>{{ error() }}</p>
      </div>
    }
    <div [class.mr-notice]="show()" [class.mr-notice--neutral]="show()">
      <div class="mr-live" role="status">
        @if (show()) {
          <div class="mr-notice__said">
            <mat-icon aria-hidden="true">visibility_off</mat-icon>
            <p><strong>Quem ataca revela onde está.</strong> {{ words().still }}</p>
          </div>
        }
      </div>
      @if (drawn()) {
        <div class="buttons" [hidden]="!show()">
          <button matButton="outlined" type="button" [disabled]="busy()" disabledInteractive (click)="reveal()">{{ words().reveal }}</button>
          <button matButton="outlined" type="button" (click)="keep()">{{ words().keep }}</button>
        </div>
      }
    </div>
  `,
  styles: `
    :host:has(.mr-live:empty):not(:has([role='alert'])) {
      position: absolute;
    }

    .mr-notice--neutral {
      flex-direction: column;
      gap: 12px;
      padding: 14px 16px;
      background: var(--mr-ground);
    }

    .buttons[hidden] {
      display: none;
    }

    .mr-notice__said {
      flex: none;
    }

    .buttons {
      display: flex;
      align-self: stretch;
      flex-wrap: wrap;
      gap: 8px;
    }

    button {
      --mat-button-outlined-container-height: 44px;
      --mat-button-outlined-label-text-color: var(--mr-ink);
      flex: 1 1 0;
      min-width: max-content;
      padding: 0 10px;
      background: var(--mr-surface);
      white-space: nowrap;
    }
  `,
})
export class HiddenReminder {
  private readonly api = inject(CombatClient);
  private readonly kept = inject(HiddenKept);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  readonly campaignId = input.required<string>();
  readonly encounter = input.required<Encounter | null | undefined>();
  readonly attackerId = input.required<string>();
  readonly master = input(false);
  readonly state = input.required<CombatState>();

  protected readonly busy = signal(false);
  private readonly attacker = computed(() =>
    this.encounter()?.combatants.find((c) => c.id === this.attackerId()),
  );
  private readonly turn = linkedSignal<Encounter | null | undefined, string>({
    source: () => this.encounter(),
    computation: (e, previous) => (e ? turnOf(e, previous?.value || this.kept.turn) : ''),
  });
  private readonly key = computed(
    () => `${this.encounter()?.id}:${this.turn()}:${this.attackerId()}`,
  );
  /** The live region is in the page one render before its text, so that the text is announced. */
  private readonly rendered = signal(false);
  protected readonly show = computed(
    () =>
      this.rendered() &&
      this.master() &&
      !!this.attacker()?.hidden &&
      !this.kept.keys().has(this.key()),
  );
  /** Goes with the notice and with the turn. */
  protected readonly error = linkedSignal({
    source: () => this.show() && this.key(),
    computation: () => '',
  });
  /** Once shown it stays, hidden, so the focus inside it can be moved. */
  protected readonly drawn = linkedSignal<boolean, boolean>({
    source: this.show,
    computation: (show, last) => show || !!last?.value,
  });
  protected readonly words = computed(() => {
    const name = this.attacker()?.label ?? '';
    const o = article(name);
    return {
      still: `${upFirst(o)} ${name} continua escondid${o} dos jogadores.`,
      reveal: `Revelar ${name}`,
      keep: `Manter escondid${o}`,
    };
  });

  constructor() {
    afterNextRender(() => this.rendered.set(true));
    afterRenderEffect(() => {
      if (!this.show()) {
        this.leaveFocus();
      }
    });
  }

  protected keep(): void {
    this.kept.turn = this.turn();
    this.kept.keys.update((k) => new Set(k).add(this.key()));
  }

  protected async reveal(): Promise<void> {
    const e = this.encounter();
    if (!e || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      this.state().apply(
        await this.api.moves.setHidden(this.campaignId(), e.id, this.attackerId(), false),
      );
    } catch (err) {
      this.error.set(combatErrorMessage(err, `revelar ${this.attacker()?.label ?? 'a criatura'}`));
    } finally {
      this.busy.set(false);
    }
  }

  private leaveFocus(): void {
    const host = this.host.nativeElement;
    if (!host.contains(document.activeElement)) {
      return;
    }
    const head = host.parentElement?.querySelector(RESULTS)?.querySelector<HTMLElement>(HEADS);
    if (head) {
      head.tabIndex = -1;
      head.focus();
    }
  }
}
