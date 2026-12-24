import { NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  type MembersDraft,
  type Place,
  type ZoneMembersSource,
  membersModel,
  membersTitle,
  putIn,
} from '../../../../core/combat/zone-members';
import { ChoiceRow } from '../../../../shared/choice-row/choice-row';
import { CombatantToken } from '../../../../shared/combatant-token/combatant-token';
import { keepClear } from '../../../../shared/scroll-clearance/scroll-clearance';

let nextId = 0;

/** Who the edit lists: the list the save replaces, and the one it was read from. */
export interface MembersSave {
  readonly members: readonly { readonly combatantId: string; readonly near: boolean }[];
  readonly seen: readonly { readonly combatantId: string; readonly near: boolean }[];
}

/**
 * "Quem está na área": the master says who is in a zone of a combat without a map (RN-37). One row for each combatant
 * that stands; a sentence says what saving does before he saves. Only his own changes are kept, so a list that changes
 * meanwhile is read under them. Under 1024 px the sentence and the buttons are the foot of the screen, over the page.
 */
@Component({
  selector: 'app-zone-members-edit',
  imports: [ChoiceRow, CombatantToken, MatButtonModule, MatIconModule, NgTemplateOutlet],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './zone-members-edit.html',
  styleUrl: './zone-members-edit.scss',
})
export class ZoneMembersEdit {
  readonly zone = input.required<ZoneMembersSource>();
  /** The combatants in the order of the initiative. */
  readonly combatants = input.required<readonly Combatant[]>();
  /** A call is in the air. */
  readonly busy = input(false);
  /** A refusal of the last save. */
  readonly error = input('');
  readonly save = output<MembersSave>();
  readonly dismiss = output<void>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly foot = viewChild<ElementRef<HTMLElement>>('foot');
  private readonly draft = signal<MembersDraft>(new Map());

  protected readonly id = `zone-members-${nextId++}`;
  protected readonly words = computed(() => membersTitle(this.zone()));
  protected readonly model = computed(() =>
    membersModel(this.zone(), this.combatants(), this.draft()),
  );

  constructor() {
    // Where the foot is fixed over the page, what is focused or scrolled into view stops above it.
    keepClear(() => this.foot()?.nativeElement, 'bottom');
    // The page shows the title and the focus goes to the first row.
    const injector = inject(Injector);
    // The button is off while the call is in the air, which drops the focus: a refusal gives it back.
    effect(() => {
      if (this.busy() || !this.error()) {
        return;
      }
      afterNextRender(
        () => {
          const host = this.host.nativeElement;
          if (document.activeElement === null || document.activeElement === document.body) {
            (
              host.querySelector<HTMLElement>('.ed__save:not(:disabled)') ??
              host.querySelector<HTMLElement>('.ed__btn')
            )?.focus({ preventScroll: true });
          }
        },
        { injector },
      );
    });
    afterNextRender(
      () => {
        const host = this.host.nativeElement;
        host.querySelector('h4')?.scrollIntoView?.({ block: 'start' });
        host
          .querySelector<HTMLElement>('input:not(:disabled), [role="radio"][tabindex="0"]')
          ?.focus({ preventScroll: true });
      },
      { injector },
    );
  }

  protected put(id: string, place: Place): void {
    this.draft.update((draft) => putIn(this.zone(), draft, id, place));
  }

  protected submit(): void {
    const m = this.model();
    if (m.dirty && !this.busy()) {
      this.save.emit({ members: m.members, seen: m.seen });
    }
  }
}
