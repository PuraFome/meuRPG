import { Directive, ElementRef, Renderer2, effect, inject, input } from '@angular/core';

import { type Sided, bySide } from '../../../../core/combat/target-side';

/** One who can be picked: its id, and what it reads when no `text` is given. */
export interface SideOption extends Sided {
  readonly id: string;
  readonly label?: string;
}

/**
 * The options of a native list of targets: the other side, then the attacker's own in a group under its heading. A
 * directive writes them, since a `select` takes no component inside it.
 */
@Directive({ selector: 'select[appSideSelect]' })
export class SideSelect<T extends SideOption> {
  readonly rows = input.required<readonly T[]>();
  readonly chosen = input('');
  /** The first option, for no one; none where somebody has to be picked. */
  readonly none = input('');
  readonly text = input<(row: T) => string>((row) => row.label ?? '');

  private readonly select: HTMLSelectElement = inject(ElementRef).nativeElement;
  private readonly dom = inject(Renderer2);

  constructor() {
    effect(() => {
      const { others, own } = bySide(this.rows());
      const head = own[0]?.head;
      const group: HTMLOptGroupElement | null = head ? this.dom.createElement('optgroup') : null;
      group?.setAttribute('label', head ?? '');
      group?.append(...own.map((row) => this.option(row.id, this.text()(row))));
      const first = this.none() ? [this.option('', this.none())] : [];
      const rest = others.map((row) => this.option(row.id, this.text()(row)));
      this.select.replaceChildren(...first, ...rest, ...(group ? [group] : []));
    });
  }

  private option(value: string, text: string): HTMLOptionElement {
    const option: HTMLOptionElement = this.dom.createElement('option');
    option.value = value;
    option.textContent = text;
    option.selected = value === this.chosen();
    return option;
  }
}
