import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDividerModule } from '@angular/material/divider';
import { MatIconModule } from '@angular/material/icon';
import { MatMenuModule } from '@angular/material/menu';

import {
  CombatantKind,
  type Encounter,
  EncounterStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { namedByKind } from '../unplaced/unplaced-notice';

/** A creature, or a band in one change, to show or to hide again. */
export interface Reveal {
  readonly id: string | readonly string[];
  readonly hidden: boolean;
}

/**
 * The hidden creatures over the order (#1905), the master's alone: from two on, "Revelar" shows them all or one kind in one
 * change, and the line that follows takes it back until the turn passes or who is hidden changes.
 */
@Component({
  selector: 'app-hidden-band',
  changeDetection: ChangeDetectionStrategy.OnPush,
  // On the phone the band stands in the head; with a title, on a line of its own under it.
  host: { '[class.own]': 'ownLine()' },
  imports: [MatButtonModule, MatDividerModule, MatIconModule, MatMenuModule],
  template: `
    @if (hidden().length >= 2) {
      <div class="mo-band">
        <mat-icon aria-hidden="true">visibility_off</mat-icon>
        <b>{{ hidden().length }} escondidos</b>
        @if (kinds().length === 1) {
          <button
            matButton="outlined"
            type="button"
            [disabled]="busy()"
            [attr.aria-label]="'Revelar os ' + hidden().length + ' escondidos aos jogadores'"
            (click)="reveal(hidden())"
          >
            <mat-icon aria-hidden="true">visibility</mat-icon>Revelar os {{ hidden().length }}
          </button>
        } @else {
          <button
            matButton="outlined"
            type="button"
            [disabled]="busy()"
            aria-label="Revelar aos jogadores"
            [matMenuTriggerFor]="menu"
          >
            Revelar<mat-icon iconPositionEnd aria-hidden="true">expand_more</mat-icon>
          </button>
          <mat-menu #menu="matMenu" xPosition="before">
            <button mat-menu-item type="button" (click)="reveal(hidden())">
              Todos os escondidos {{ hidden().length }}
            </button>
            <mat-divider />
            @for (kind of kinds(); track kind.key) {
              <button mat-menu-item type="button" (click)="reveal(kind.members)">
                {{ kind.label }} @if (kind.members.length > 1) { {{ kind.members.length }} }
              </button>
            }
          </mat-menu>
        }
      </div>
    }
    <div role="status">
      @if (shown(); as s) {
        <p class="mo-shown">
          <mat-icon aria-hidden="true">visibility</mat-icon><b>{{ s.label }} à vista</b>
          <button
            matButton
            type="button"
            [disabled]="busy()"
            [attr.aria-label]="'Esconder de novo ' + s.label"
            (click)="ask.emit({ id: s.ids, hidden: true })"
          >
            Esconder
          </button>
        </p>
      }
    </div>
  `,
  styles: `
    :host {
      flex: 1 1 0;
      min-width: 0;
    }

    :host(.own) {
      order: 1;
      flex-basis: 100%;
    }

    .mo-band,
    .mo-shown {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--mr-space-2);
      margin: 0;
    }

    b {
      flex: 1 1 auto;
      min-width: 0;
      overflow-wrap: anywhere;
    }

    button {
      min-height: 44px;
    }
  `,
})
export class HiddenBand {
  readonly encounter = input.required<Encounter>();
  readonly busy = input(false);
  readonly ownLine = input(true);
  readonly ask = output<Reveal>();

  protected readonly hidden = computed(() =>
    this.encounter().status === EncounterStatus.ACTIVE
      ? this.encounter().combatants.filter((c) => c.hidden && c.kind === CombatantKind.NPC)
      : [],
  );
  /** By the bestiary's creature and the name without its number. */
  protected readonly kinds = computed(() => {
    const kinds = new Map<string, ReturnType<typeof this.hidden>>();
    for (const c of this.hidden()) {
      const key = `${c.bestiaryCreatureKey}|${c.label.replace(/ \d+$/, '')}`;
      kinds.set(key, [...(kinds.get(key) ?? []), c]);
    }
    return [...kinds].map(([key, members]) => ({ key, members, label: namedByKind(members) }));
  });
  private readonly turn = computed(() => {
    const e = this.encounter();
    return `${e.round}:${e.currentCombatantId}:${e.masterTurn}`;
  });
  private readonly who = computed(() =>
    this.hidden()
      .map((c) => c.id)
      .sort()
      .join(),
  );
  /** What the last "Revelar" asked for, and who stays hidden once it is done. */
  private readonly asked = signal<{
    readonly ids: readonly string[];
    readonly label: string;
    readonly turn: string;
    readonly left: string;
    seen: boolean;
  } | null>(null);
  protected readonly shown = computed(() => {
    const a = this.asked();
    return a && a.turn === this.turn() && a.left === this.who() ? a : null;
  });

  constructor() {
    // Once the line was said and the turn or who is hidden moved on, it does not come back.
    effect(() => {
      const now = this.shown();
      untracked(() => {
        const a = this.asked();
        if (now) {
          now.seen = true;
        } else if (a?.seen) {
          this.asked.set(null);
        }
      });
    });
  }

  protected reveal(members: ReturnType<typeof this.hidden>): void {
    const ids = members.map((c) => c.id);
    const left = this.hidden()
      .map((c) => c.id)
      .filter((id) => !ids.includes(id));
    this.asked.set({
      ids,
      label: namedByKind(members),
      turn: this.turn(),
      left: left.sort().join(),
      seen: false,
    });
    this.ask.emit({ id: ids, hidden: false });
  }
}
