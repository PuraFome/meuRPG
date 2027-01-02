import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import {
  type Combatant,
  CombatantKind,
  CombatantSide,
  type Encounter,
  EncounterStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { isPlayer } from '../../../../core/combat/combat-view';
import { listNames } from '../../../../core/combat/joint-turn';
import { groupLabel } from '../../../../core/combat/monsters';
import { FocusAfter } from '../focus-after';

/** The copies of one creature together: the same one of the bestiary and the same name without its number. */
export function kindsOf(list: readonly Combatant[]): Combatant[][] {
  const kinds = new Map<string, Combatant[]>();
  for (const c of list) {
    const key = `${c.bestiaryCreatureKey}|${c.label.replace(/ \d+$/, '')}`;
    kinds.set(key, [...(kinds.get(key) ?? []), c]);
  }
  return [...kinds.values()];
}

/** "Goblin 1 e 2 e Ogro". */
export const namedByKind = (list: readonly Combatant[]) =>
  listNames(kindsOf(list).map((kind) => groupLabel(kind.map((c) => c.label))));

/**
 * Who has no square (#1683), the master's alone. Before the combat begins it says where the app will put each NPC; once it
 * runs, who is off the map. A player's character or creature only enters the map when the master places it.
 */
@Component({
  selector: 'app-unplaced-notice',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  template: `
    @if (waiting().length > 0) {
      <div class="mr-notice mr-notice--neutral">
        <mat-icon aria-hidden="true">pin_drop</mat-icon>
        <div class="body">
          <p>
            <strong>{{ waitingText() }} ainda sem quadrado no mapa.</strong> Quando o combate começar,
            o app coloca:
          </p>
          <ul>
            @if (around().length > 0) {
              <li>
                <strong>{{ named(around()) }}</strong>
                @if (onPoint() !== undefined) {
                  {{ onPoint() ? 'em volta do ponto do encontro' : 'perto do meio do mapa' }}
                }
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
          <button matButton="outlined" type="button" [disabled]="busy()" (click)="press(ids(waiting()))">
            {{ placeAll() }}
          </button>
        </div>
      </div>
    }
    @for (g of left(); track g.button) {
      <div class="mr-notice mr-notice--warning">
        <mat-icon aria-hidden="true">warning</mat-icon>
        <div class="body">
          <p>
            <strong
              >{{ named(g.list) }} {{ g.list.length > 1 ? g.many : g.one }} fora do mapa{{ g.end }}</strong
            >
            {{ g.why }}
          </p>
          <button matButton="outlined" type="button" [disabled]="busy()" (click)="press(ids(g.list))">
            {{ g.button }}
          </button>
        </div>
      </div>
    }
    @for (c of ofPlayers(); track c.id) {
      <div class="mr-notice mr-notice--warning">
        <mat-icon aria-hidden="true">warning</mat-icon>
        <div class="body">
          <p>
            <strong>{{ c.label }} está sem quadrado no mapa.</strong>
            {{ c.kind === creature ? 'A criatura de um jogador' : 'Um personagem de jogador' }} só
            entra no mapa quando você coloca.
          </p>
          <button matButton="outlined" type="button" [disabled]="busy()" (click)="press([c.id])">
            Colocar {{ c.label }} {{ group() ? 'perto do grupo' : 'no mapa' }}
          </button>
          <p>{{ refused().has(c.id) ? 'Não há quadrado livre neste mapa.' : 'Depois, arraste até o quadrado certo.' }}</p>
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
  /** The fight's battle point is on the map the page holds; `undefined` when the page does not know. */
  readonly onPoint = input<boolean | undefined>(false);
  /** Whom the last "Colocar" found no free square for. */
  readonly refused = input<ReadonlySet<string>>(new Set());
  readonly busy = input(false);
  /** The combatants to place, in the order to place them. */
  readonly place = output<readonly string[]>();

  protected readonly setup = computed(() => this.encounter().status === EncounterStatus.SETUP);
  protected readonly creature = CombatantKind.CREATURE;
  /** Whom the server never places by itself: the players' characters and creatures. */
  protected readonly ofPlayers = computed(() =>
    this.unplaced().filter((c) => c.kind !== CombatantKind.NPC),
  );
  private readonly npcs = computed(() =>
    this.unplaced().filter((c) => c.kind === CombatantKind.NPC),
  );
  /** Before the fight, those the app places when it begins. */
  protected readonly waiting = computed(() =>
    this.setup() ? this.npcs().filter((c) => !this.refused().has(c.id)) : [],
  );
  /** The NPCs off the map: a lack of room is said only of those a "Colocar" could not place. */
  protected readonly left = computed(() => {
    const full = this.npcs().filter((c) => this.refused().has(c.id));
    const off = this.setup() ? [] : this.npcs().filter((c) => !full.includes(c));
    const button = off.length > 1 ? `os ${off.length}` : off[0]?.label;
    return [
      {
        list: full,
        one: 'ficou',
        many: 'ficaram',
        end: ':',
        why: 'não há quadrado livre.',
        button: 'Tentar de novo',
      },
      { list: off, one: 'está', many: 'estão', end: '.', why: '', button: `Colocar ${button}` },
    ].filter((g) => g.list.length > 0);
  });
  /** A player's character has a square, so an ally goes beside it. */
  protected readonly group = computed(() =>
    this.encounter().combatants.some((c) => isPlayer(c) && c.placed),
  );
  protected readonly beside = computed(() =>
    this.group() ? this.waiting().filter((c) => c.side === CombatantSide.PARTY) : [],
  );
  protected readonly around = computed(() =>
    this.waiting().filter((c) => !this.beside().includes(c)),
  );
  protected readonly named = namedByKind;
  protected readonly waitingText = computed(() => {
    const list = this.waiting();
    return list.length > 1 ? `${list.length}` : list[0].label;
  });
  protected readonly placeAll = computed(() => {
    const list = this.waiting();
    return `Colocar ${list.length > 1 ? `os ${list.length}` : list[0].label} agora`;
  });
  private readonly focus = new FocusAfter(
    () =>
      this.unplaced()
        .map((c) => c.id)
        .join(),
    () => this.busy(),
    (host) =>
      [
        host.querySelector<HTMLElement>('button'),
        document.querySelector<HTMLElement>('app-order-list h2, app-initiative-setup h2'),
        document.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]'),
        document.querySelector<HTMLElement>('h1'),
      ].find((el) => el && !el.closest('[hidden]')),
  );

  protected press(ids: readonly string[]): void {
    this.focus.arm();
    this.place.emit(ids);
  }

  /** Who is not of the party first, as the server does when the combat begins; each side in the order's own order. */
  protected ids(list: readonly Combatant[]): string[] {
    const ally = (c: Combatant) => Number(c.side === CombatantSide.PARTY);
    return [...list].sort((a, b) => ally(a) - ally(b)).map((c) => c.id);
  }
}
