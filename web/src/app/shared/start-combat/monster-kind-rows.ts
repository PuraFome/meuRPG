import { ChangeDetectionStrategy, Component, input, model } from '@angular/core';

import { type MonsterKind, kindHidden, kindSub } from './monster-kinds';
import { NpcRow } from './npc-row';

/** The rows of the monsters' kinds, the NPCs' rows: each with its number and its "Escondido no início". */
@Component({
  selector: 'app-monster-kind-rows',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [NpcRow],
  template: `
    @for (k of kinds(); track k.key) {
      <app-npc-row
        data-testid="monster-kind"
        [name]="k.namePt"
        [sub]="sub(k)"
        [count]="k.count"
        [max]="max()"
        [hidden]="hidden(k)"
        [ally]="!!k.ally"
        (countChange)="change(k.key, { count: $event })"
        (hiddenChange)="change(k.key, { hidden: $event, chose: true })"
        (allyChange)="change(k.key, { ally: $event })"
      />
    }
  `,
  styles: `
    :host {
      display: block;
    }
  `,
})
export class MonsterKindRows {
  readonly kinds = model.required<readonly MonsterKind[]>();
  /** The most of one kind. */
  readonly max = input.required<number>();

  protected readonly sub = kindSub;
  protected readonly hidden = kindHidden;

  protected change(key: string, over: Partial<MonsterKind>): void {
    this.kinds.update((list) => list.map((k) => (k.key === key ? { ...k, ...over } : k)));
  }
}
