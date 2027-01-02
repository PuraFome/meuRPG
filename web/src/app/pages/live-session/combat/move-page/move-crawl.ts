import {
  ChangeDetectionStrategy,
  Component,
  type Signal,
  computed,
  effect,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';

import type {
  Combatant,
  GetMoveOptionsResponse,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { crawlReachDft, standUpRow } from '../../../../core/combat/stand-up';
import { tight } from '../../../../core/format/text';
import { metersFixed } from '../../../../core/units';
import { ActionRow } from '../action-groups/action-row';

const metres = (dft: number) => metersFixed(dft / 10);

/** A crawl on "Mover" (`Combatant.crawling`, never the condition): its circle, and the options once it stood up. */
export function crawlOf(
  own: Signal<Combatant | null>,
  options: Signal<GetMoveOptionsResponse | null>,
  left: Signal<number>,
  jumping: Signal<boolean>,
) {
  const on = computed(() => !jumping() && !!own()?.crawling);
  const ringDft = computed(() => (on() ? crawlReachDft(left()) : left()));
  // Squares priced for a crawl it no longer does: not drawn while the new ones are read.
  const stale = computed(
    () => !!own() && !standUpRow(own()!) && !!options()?.reachable.some((s) => s.crawlExtraDft > 0),
  );
  const ring = computed(() => metres(ringDft()));
  return {
    own,
    left,
    on,
    ringDft,
    ring,
    stale,
    options: computed(() => (stale() ? null : options())),
  };
}

/** The line of the crawl and "Levantar-se", over the map, and what is read aloud once it stood up. */
@Component({
  selector: 'app-move-crawl',
  imports: [ActionRow],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (crawl().on() && !off()) {
      <p class="crawl__line" style="margin: 0 0 var(--mr-space-1)">Rastejando, cada metro conta dobrado: até <b>{{ crawl().ring() }}</b>.</p>
      @if (row(); as r) {
        <app-action-row name="Levantar-se" [detail]="r.detail" button="Levantar-se" buttonLabel="Levantar-se" [off]="r.off || !!locked()" [reason]="locked() || r.reason" [busy]="busy()" [ownWait]="true" (press)="pressed.set(r.id); said.set(''); standUp.emit()" />
      }
    }
    <p class="mr-visually-hidden" role="status">{{ said() }}</p>
  `,
  host: { style: 'display: block' },
})
export class MoveCrawl {
  readonly crawl = input.required<ReturnType<typeof crawlOf>>();
  readonly off = input(false);
  readonly release = input(false);
  readonly busy = input(false);
  readonly locked = input('');
  readonly standUp = output<void>();
  readonly stood = output<void>();
  protected readonly pressed = signal('');

  protected readonly row = computed(() => {
    const own = this.crawl().own();
    const row = own && !this.release() ? standUpRow(own) : null;
    if (!own || !row) {
      return null;
    }
    // Counted as the page counts what is left, which a drag halves: only the answer says whether it does.
    const read = this.crawl().options();
    const cost = Math.floor(own.standUpCostDft / (read?.draggingHalved ? 2 : 1));
    const price = cost > 0 ? `Gasta ${metres(cost)}. ` : '';
    // Less left than the combatant has, and not said to be halved: what stays is not known.
    const short = !read?.draggingHalved && (read?.movementLeftDft ?? 0) < own.movementLeftDft;
    const then =
      row.off || !read || short ? '' : `Depois restam ${metres(this.crawl().left() - cost)}.`;
    return { id: own.id, off: row.off, reason: row.reason, detail: tight(price + then) };
  });
  protected readonly said = signal('');

  constructor() {
    // A press that ended with the creature still down (refused, or cancelled) is forgotten.
    effect(() => this.busy() || untracked(() => this.row() && this.pressed.set('')));
    // Said once: what changes later is not said again, and takes no focus.
    effect(() => {
      const own = this.crawl().own();
      if (own && own.id === this.pressed() && !standUpRow(own)) {
        untracked(() => {
          this.pressed.set('');
          this.said.set(tight(`${own.label} se levantou. Restam ${metres(this.crawl().left())}.`));
          this.stood.emit();
        });
      }
    });
  }
}
