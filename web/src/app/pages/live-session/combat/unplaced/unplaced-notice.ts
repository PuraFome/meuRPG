import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import {
  type Combatant,
  CombatantSide,
  type Encounter,
  EncounterStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { isPlayer } from '../../../../core/combat/combat-view';
import { listNames } from '../../../../core/combat/joint-turn';
import { groupLabel } from '../../../../core/combat/monsters';

/** "Goblin 1 e 2 e Ogro": the copies of one name together. */
export function namedByKind(list: readonly Combatant[]): string {
  const kinds = new Map<string, string[]>();
  for (const c of list) {
    const base = c.label.replace(/ \d+$/, '');
    kinds.set(base, [...(kinds.get(base) ?? []), c.label]);
  }
  return listNames([...kinds.values()].map(groupLabel));
}

/**
 * Who has no square (#1683), the master's alone. Before the combat begins it says where the app will put each NPC; once it
 * runs, who was left out. A player's character only enters the map when the master places it.
 */
@Component({
  selector: 'app-unplaced-notice',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  template: `
    @if (others().length > 0) {
      <div class="mr-notice" [class]="setup() ? 'mr-notice--neutral' : 'mr-notice--warning'">
        <mat-icon aria-hidden="true">{{ setup() ? 'pin_drop' : 'warning' }}</mat-icon>
        <div class="body">
          @if (setup()) {
            <p>
              <strong>{{ waiting() }} ainda sem quadrado no mapa.</strong> Quando o combate começar,
              o app coloca:
            </p>
            <ul>
              @if (around().length > 0) {
                <li>
                  <strong>{{ named(around()) }}</strong>
                  {{ onPoint() ? 'em volta do ponto do encontro' : 'perto do meio do mapa' }}
                </li>
              }
              @if (beside().length > 0) {
                <li>
                  <strong>{{ named(beside()) }}</strong>, {{ beside().length > 1 ? 'aliados' : 'aliado' }},
                  perto do grupo
                </li>
              }
            </ul>
            <p>Para escolher outro lugar, coloque agora e arraste no mapa.</p>
          } @else {
            <p>
              <strong>{{ named(others()) }} {{ others().length > 1 ? 'ficaram' : 'ficou' }} fora do mapa:</strong>
              não há quadrado livre.
            </p>
          }
          <button matButton="outlined" type="button" [disabled]="busy()" (click)="place.emit(ids(others()))">
            {{ setup() ? placeAll() : 'Tentar de novo' }}
          </button>
        </div>
      </div>
    }
    @for (c of players(); track c.id) {
      <div class="mr-notice mr-notice--warning">
        <mat-icon aria-hidden="true">warning</mat-icon>
        <div class="body">
          <p>
            <strong>{{ c.label }} está sem quadrado no mapa.</strong> Um personagem de jogador só
            entra no mapa quando você coloca.
          </p>
          <button matButton="outlined" type="button" [disabled]="busy()" (click)="place.emit([c.id])">
            Colocar {{ c.label }} {{ group() ? 'perto do grupo' : 'no mapa' }}
          </button>
          <p>Depois, arraste até o quadrado certo.</p>
        </div>
      </div>
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    .body {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--mr-space-2);
      min-width: 0;
      overflow-wrap: anywhere;
    }

    p,
    ul {
      margin: 0;
    }

    ul {
      padding-inline-start: var(--mr-space-5);
    }
  `,
})
export class UnplacedNotice {
  readonly encounter = input.required<Encounter>();
  readonly unplaced = input.required<readonly Combatant[]>();
  /** The fight's battle point is on the map the page holds. */
  readonly onPoint = input(false);
  readonly busy = input(false);
  /** The combatants to place, in the fight's order. */
  readonly place = output<readonly string[]>();

  protected readonly setup = computed(() => this.encounter().status === EncounterStatus.SETUP);
  protected readonly players = computed(() => this.unplaced().filter(isPlayer));
  protected readonly others = computed(() => this.unplaced().filter((c) => !isPlayer(c)));
  /** A player's character has a square, so an ally goes beside it. */
  protected readonly group = computed(() =>
    this.encounter().combatants.some((c) => isPlayer(c) && c.placed),
  );
  protected readonly beside = computed(() =>
    this.group() ? this.others().filter((c) => c.side === CombatantSide.PARTY) : [],
  );
  protected readonly around = computed(() =>
    this.others().filter((c) => !this.beside().includes(c)),
  );
  protected readonly named = namedByKind;
  protected readonly waiting = computed(() => {
    const list = this.others();
    return list.length > 1 ? `${list.length}` : list[0].label;
  });
  protected readonly placeAll = computed(() => {
    const list = this.others();
    return `Colocar ${list.length > 1 ? `os ${list.length}` : list[0].label} agora`;
  });

  protected ids(list: readonly Combatant[]): string[] {
    return list.map((c) => c.id);
  }
}
