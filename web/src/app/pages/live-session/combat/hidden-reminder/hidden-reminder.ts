import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injectable,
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
import { article } from '../../../../core/format/article';
import { upFirst } from '../../../../core/format/text';

/** The "Manter escondido" answers, one for a turn, in the page's memory: they outlast the sheet. */
@Injectable({ providedIn: 'root' })
export class HiddenKept {
  private readonly keys = signal<ReadonlySet<string>>(new Set());

  has(key: string): boolean {
    return this.keys().has(key);
  }

  keep(key: string): void {
    this.keys.update((k) => new Set(k).add(key));
  }
}

const RESULTS = 'app-attack-result, app-cast-result, app-npc-result';
const HEADS = '.res__head, .res__d20, .sentence, .tg__head, .part';

/** Under the result of a hidden creature's attack (#1916). Never takes the focus; when it goes with it inside, the result's head does. */
@Component({
  selector: 'app-hidden-reminder',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  template: `
    @if (drawn()) {
      @if (error()) {
        <div class="mr-notice mr-notice--danger" role="alert">
          <mat-icon aria-hidden="true">error</mat-icon>
          <p>{{ error() }}</p>
        </div>
      }
      <div class="mr-notice mr-notice--neutral" role="status" [hidden]="!show()">
        <div class="mr-notice__said">
          <mat-icon aria-hidden="true">visibility_off</mat-icon>
          <p><strong>Quem ataca revela onde está.</strong> {{ words().still }}</p>
        </div>
        <div class="buttons">
          <button matButton="outlined" type="button" [disabled]="busy()" (click)="reveal()">{{ words().reveal }}</button>
          <button matButton="outlined" type="button" (click)="keep()">{{ words().keep }}</button>
        </div>
      </div>
    }
  `,
  styles: `
    :host:not(:has([role]:not([hidden]))) {
      display: none;
    }

    .mr-notice--neutral {
      flex-direction: column;
      gap: 12px;
      padding: 14px 16px;
      background: var(--mr-ground);
    }

    [hidden] {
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
  protected readonly error = signal('');
  private readonly attacker = computed(() =>
    this.encounter()?.combatants.find((c) => c.id === this.attackerId()),
  );
  private readonly key = computed(() => {
    const e = this.encounter();
    return `${e?.id}:${e?.round}:${e?.currentCombatantId}:${this.attackerId()}`;
  });
  protected readonly show = computed(
    () => this.master() && !!this.attacker()?.hidden && !this.kept.has(this.key()),
  );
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
    afterRenderEffect(() => {
      if (!this.show()) {
        this.leaveFocus();
      }
    });
  }

  protected keep(): void {
    this.kept.keep(this.key());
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
