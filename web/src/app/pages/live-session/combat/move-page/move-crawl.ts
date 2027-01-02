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
    () => !own()?.crawling && !!options()?.reachable.some((s) => s.crawlExtraDft > 0),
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
      <p class="crawl__line" style="margin: 0 0 var(--mr-space-2)">Rastejando, cada metro conta dobrado: até <b>{{ crawl().ring() }}</b>.</p>
      @if (row(); as r) {
        <app-action-row name="Levantar-se" [detail]="r.detail" button="Levantar-se" buttonLabel="Levantar-se" [off]="r.off" [busy]="busy()" (press)="pressed.set(r.id); standUp.emit()" />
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
  readonly standUp = output<void>();
  readonly stood = output<void>();
  protected readonly pressed = signal('');

  protected readonly row = computed(() => {
    const own = this.crawl().own();
    const row = own && !this.release() ? standUpRow(own) : null;
    if (!own || !row) {
      return null;
    }
    const cost = own.standUpCostDft;
    const then = row.off ? row.reason : `Depois restam ${metres(own.movementLeftDft - cost)}.`;
    const price = cost > 0 ? `Gasta ${metres(cost)}. ` : '';
    return { id: own.id, off: row.off, detail: tight(price + then) };
  });
  protected readonly said = computed(() => {
    const own = this.crawl().own();
    return own && own.id === this.pressed() && !standUpRow(own)
      ? tight(`${own.label} se levantou. Restam ${metres(this.crawl().left())}.`)
      : '';
  });
  private readonly done = computed(() => !!this.said());

  constructor() {
    effect(() => this.done() && untracked(() => this.stood.emit()));
  }
}
