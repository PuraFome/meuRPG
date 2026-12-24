import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  computed,
  effect,
  inject,
  input,
  untracked,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Attack, Creature } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CreaturesClient } from '../../../../core/creatures/creatures-client';
import { AttackText } from '../../../../shared/attack-text/attack-text';
import { StatBlockLoad } from '../npc-card/stat-block-load';

/** The characters of a name a basic sheet keeps (`statblock.MaxAttackName`). */
const SHEET_NAME = 40;

/** The stat block's action of an attack line, as the server finds it: by its key, or for a sheet's attack ("basic:0") the
 * one whose name, cut to what a sheet keeps, is the attack's. Several with that name: none, the server alone has the
 * numbers that tell them apart. */
function actionOf(block: Creature | null, attack: Attack) {
  const actions = block?.actions ?? [];
  const exact = actions.find((a) => a.key === attack.key);
  const name = attack.namePt || attack.name;
  const cut = (full: string) => [...full].slice(0, SHEET_NAME).join('');
  const named = attack.key.includes('#')
    ? []
    : actions.filter((a) => cut(a.namePt || a.name) === name);
  return exact ?? (named.length === 1 ? named[0] : undefined);
}

/** Under the chosen attack, for the master (#1637): its text says more than the app applies, with the text folded. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-attack-says-more',
  imports: [AttackText, MatButtonModule, MatIconModule],
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--mr-space-2);
    }

    .more__note {
      display: flex;
      align-items: flex-start;
      gap: 6px;
      margin: 0;
      font-size: var(--mr-font-14);
      color: var(--mr-ink-muted);
    }

    .more__note .mat-icon {
      flex: none;
      width: 18px;
      height: 18px;
      font-size: var(--mr-font-18);
    }

    .more__failed {
      margin: 0;
      font-size: var(--mr-font-14);
      color: var(--mr-danger-ink);
    }

    .more__retry {
      min-height: 44px;
    }

    @media (max-width: 599px) {
      .more__retry {
        min-height: 48px;
      }
    }
  `,
  template: `
    <p class="more__note" tabindex="-1" #note>
      <mat-icon aria-hidden="true">info</mat-icon>
      O texto diz algo que o app não calcula: leia o lembrete.
    </p>
    <!-- On the page through reading, failing and reading again: only its text changes, so it is announced. -->
    <div aria-live="polite">
      @if (load.state() === 'failed') {
        <p class="more__failed">Não deu para ler a ficha da criatura.</p>
      }
    </div>
    @if (load.state() === 'failed') {
      <button matButton="outlined" type="button" class="more__retry" (click)="tryAgain()">
        <mat-icon aria-hidden="true">refresh</mat-icon>Tentar de novo
      </button>
    }
    @if (action(); as a) {
      <app-attack-text [text]="a.text" [actionKey]="a.key" [name]="a.namePt || a.name" />
    }
  `,
})
export class AttackSaysMore {
  readonly attack = input.required<Attack>();
  readonly campaignId = input.required<string>();
  /** The attacker's stat block, for an attack whose key does not name it. */
  readonly creatureKey = input('');

  private readonly creatures = inject(CreaturesClient);
  protected readonly load = new StatBlockLoad();
  private readonly note = viewChild<ElementRef<HTMLElement>>('note');
  private readonly key = computed(() => {
    const key = this.attack().key;
    return key.includes('#') ? key.split('#')[0] : this.creatureKey();
  });
  protected readonly action = computed(() => {
    const a = actionOf(this.load.block(), this.attack());
    return a?.text ? a : undefined;
  });

  constructor() {
    effect(() => {
      const [campaignId, key] = [this.campaignId(), this.key()];
      untracked(() => {
        this.load.reset(!!(campaignId && key));
        if (campaignId && key) {
          this.load.read(this.creatures, campaignId, key, () => this.key());
        }
      });
    });
  }

  /** "Tentar de novo": the button goes with the failure, so the focus moves to the note first and stays there. */
  protected tryAgain(): void {
    this.note()?.nativeElement.focus();
    this.load.retry();
  }
}
