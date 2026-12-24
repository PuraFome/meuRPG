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
  untracked,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatMenuModule } from '@angular/material/menu';

import { zonePattern } from '../../../../core/combat/zone-pattern';
import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { ZoneView } from '../../../../core/combat/zones';
import { CombatantToken } from '../../../../shared/combatant-token/combatant-token';
import { ZoneLetter } from '../../../../shared/combat-map/zone-layer/zone-letter';
import { ZoneSwatch } from '../../../../shared/combat-map/zone-layer/zone-swatch';
import { ZoneChips } from './zone-chips';
import { type MembersSave, ZoneMembersEdit } from './zone-members-edit';
import { type ZoneNote, zoneNotice } from './zones-announce';

/**
 * "Zonas ativas": one card per spell zone on the map (RN-37), the accessible twin of the map's drawing. A card reads the spell
 * and caster, the area in meters, the save and damage, the move per turn, the notes, the time left, the concentration and who
 * stands inside; a zone the server sent with hidden details reads name, area, caster and who is seen inside, no number. The master ends a zone
 * here, after a question in place, and asks to move one (`move`; the page owns what opens). A list with no zone draws nothing,
 * but the live region stays so the first zone is announced. In a combat without a map the card shows the caster's token and
 * who is listed, and the master's "Quem está na área" opens `app-zone-members-edit` under the card's name (the page holds
 * which zone is open, `editing`).
 */
@Component({
  selector: 'app-zones-panel',
  imports: [
    CombatantToken,
    MatButtonModule,
    MatIconModule,
    MatMenuModule,
    ZoneChips,
    ZoneLetter,
    ZoneMembersEdit,
    ZoneSwatch,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './zones-panel.html',
  styleUrl: './zones-panel.scss',
})
export class ZonesPanel {
  readonly zones = input.required<readonly ZoneView[]>();
  /** The master reads the panel: the footnote says how a zone ends. */
  readonly master = input(false);
  /** Another call is in the air. */
  readonly busy = input(false);
  /** A refusal of the end, said under its question. */
  readonly error = input('');
  /** "Encerrar zona" was confirmed: the zone's id. */
  readonly end = output<string>();
  /** "Mover": the zone's id. */
  readonly move = output<string>();
  /** The combatants in the order of the initiative, for the edit of who is in an area. */
  readonly combatants = input<readonly Combatant[]>([]);
  /** The zone whose edit is open. */
  readonly editing = input<string | null>(null);
  /** A refusal of the last save of the edit. */
  readonly editError = input('');
  /** Said above the list when the zone under the edit ended. */
  readonly gone = input('');
  /** "Quem está na área" (the zone's id), or `null` to close the edit. */
  readonly edit = output<string | null>();
  /** The zone under the edit left the list. */
  readonly editGone = output<void>();
  readonly save = output<MembersSave & { readonly zoneId: string }>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly asking = signal<string | null>(null);
  /** The zone whose end is being asked: none once the zone is gone from the list. */
  protected readonly confirming = computed(() => {
    const id = this.asking();
    return id !== null && this.zones().some((z) => z.id === id) ? id : null;
  });
  protected readonly notice = signal('');
  protected readonly pattern = zonePattern;
  private known: readonly ZoneNote[] | null = null;

  constructor() {
    effect(() => {
      const id = this.editing();
      if (id !== null && !this.zones().some((z) => z.id === id && z.noMap)) {
        untracked(() => this.editGone.emit());
      }
    });
    // When the edit closes, the focus goes back to the button that opened it, or to the notice that its zone ended.
    let open: string | null = null;
    effect(() => {
      const id = this.editing();
      if (open !== null && id === null) {
        this.focusLater(
          `[data-zone="${open}"] .zp__who, [data-zone="${open}"] .zp__more, .zp__gone`,
        );
      }
      open = id;
    });
    effect(() => {
      const now = this.zones().map((z) => ({ id: z.id, label: z.label, letter: z.letter }));
      untracked(() => {
        const text = zoneNotice(this.known, now);
        this.known = now;
        if (text !== '') {
          this.notice.set(text);
        }
      });
    });
  }

  /** "Mover" of the menu: without a map, moving a zone is saying who is in it. */
  protected moveOrEdit(id: string): void {
    if (this.zones().find((z) => z.id === id)?.noMap) {
      this.edit.emit(id);
    } else {
      this.move.emit(id);
    }
  }

  protected ask(id: string): void {
    this.asking.set(id);
    this.focusLater('.zp__no');
  }

  protected cancel(id: string): void {
    this.asking.set(null);
    this.focusLater(`[data-zone="${id}"] .zp__more`);
  }

  private focusLater(selector: string): void {
    afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>(selector)?.focus(), {
      injector: this.injector,
    });
  }
}
