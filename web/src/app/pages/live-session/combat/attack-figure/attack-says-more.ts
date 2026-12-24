import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { Attack, Creature } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CreaturesClient } from '../../../../core/creatures/creatures-client';
import { AttackText } from '../../../../shared/attack-text/attack-text';

/** The stat block's action of an attack line: by its key, or for a sheet's attack by its name, when only one has it. */
function actionOf(block: Creature | null, attack: Attack) {
  const actions = block?.actions ?? [];
  const exact = actions.find((a) => a.key === attack.key);
  const name = attack.namePt || attack.name;
  const named = actions.filter((a) => name && (a.namePt || a.name).startsWith(name));
  return exact ?? (named.length === 1 ? named[0] : undefined);
}

/** Under the chosen attack, for the master (#1637): its text says more than the app applies, with the text folded. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-attack-says-more',
  imports: [AttackText, MatIconModule],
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
  `,
  template: `
    <p class="more__note">
      <mat-icon aria-hidden="true">info</mat-icon>
      O texto diz algo que o app não calcula: leia o lembrete.
    </p>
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
  private readonly block = signal<Creature | null>(null);
  private readonly key = computed(() => {
    const key = this.attack().key;
    return key.includes('#') ? key.split('#')[0] : this.creatureKey();
  });
  protected readonly action = computed(() => {
    const a = actionOf(this.block(), this.attack());
    return a?.text ? a : undefined;
  });

  constructor() {
    effect(() => {
      const [campaignId, key] = [this.campaignId(), this.key()];
      untracked(() => this.block.set(null));
      if (campaignId && key) {
        this.creatures.statBlock(campaignId, key).then(
          (block) => {
            if (this.key() === key) {
              this.block.set(block);
            }
          },
          // The note stands without the text; the next attack or card reads again.
          () => undefined,
        );
      }
    });
  }
}
