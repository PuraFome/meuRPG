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
import { DOCUMENT } from '@angular/common';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { namesOf, shortNames } from '../../../../core/combat/beside';
import { CombatClient } from '../../../../core/combat/combat-client';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import type { CombatState } from '../../../../core/combat/combat-state';
import { coverLine, opposed } from '../../../../core/combat/theatre';
import { listNames } from '../../../../core/combat/joint-turn';
import { combatantInitial, isPlayer } from '../../../../core/combat/combat-view';
import { isCreature } from '../../../../core/combat/creature-names';
import { coverMark } from '../../../../core/combat/cover';
import { CombatantToken } from '../../../../shared/combatant-token/combatant-token';
import { HiddenTag } from './hidden-tag';
import { type SaveRefusal, type WhereDraft, WhereEditor } from './where-editor';

let nextId = 0;

/**
 * "Onde cada um está" (RN-25): without a map nothing draws where anyone is, so the master marks it. Each target says its cover
 * and, when somebody is beside it, who; "Mudar" (or the order's menu) opens `WhereEditor`, which sends the cover and the whole
 * list in one call. The server applies both; the screen works out no rule.
 */
@Component({
  selector: 'app-cover-panel',
  imports: [CombatantToken, HiddenTag, MatButtonModule, MatIconModule, WhereEditor],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './cover-panel.html',
  styleUrl: './cover-panel.scss',
})
export class CoverPanel {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly document = inject(DOCUMENT);
  private readonly api = inject(CombatClient);

  /** Who can be aimed at by whoever is on turn. */
  readonly targets = input.required<readonly Combatant[]>();
  /** Everyone standing, in the order of initiative: the names, the editor's list, and whom the order's menu opens. */
  readonly everyone = input<readonly Combatant[]>([]);
  /** The order's menu asked for a combatant: the editor opens on it (`n` makes the same one count again). */
  readonly request = input<{ id: string; n: number } | null>(null);
  readonly campaignId = input.required<string>();
  readonly encounterId = input.required<string>();
  readonly state = input.required<CombatState>();
  /** The editor the menu opened closed: the focus goes back to that row's "Mais", which may be in another tab. */
  readonly backToMenu = output<string>();
  /** The menu's request is taken: the parent drops it, so that a panel made again does not open on it. */
  readonly requestTaken = output<void>();

  protected readonly id = `cover-panel-${nextId++}`;
  private readonly opened = signal<Combatant | null>(null);
  /** The combatant in the editor, as the combat says it now (as it was opened, once it is gone from the list). */
  protected readonly editing = computed(() => {
    const c = this.opened();
    return c && (this.everyone().find((o) => o.id === c.id) ?? c);
  });
  protected readonly asked = signal(0);
  protected readonly saving = signal(false);
  protected readonly refusal = signal<SaveRefusal | null>(null);
  private fromMenu = false;

  protected readonly rows = computed(() =>
    this.targets().map((c) => {
      const names = namesOf(this.everyone(), c.besideIds);
      const short = names.length ? `Junto de ${shortNames(names)}` : '';
      const full = names.length ? `Junto de ${listNames(names)}` : '';
      return {
        c,
        line: coverLine(c.coverMark),
        mark: coverMark(c.coverMark),
        beside: short,
        all: full === short ? '' : full,
        fresh: c.besideNewIds.length > 0,
      };
    }),
  );
  protected readonly others = computed(() => {
    const c = this.editing();
    return c ? this.everyone().filter((o) => !o.defeated && o.id !== c.id && opposed(c, o)) : [];
  });

  constructor() {
    effect(() => {
      const r = this.request();
      untracked(() => {
        if (!r) {
          return;
        }
        this.requestTaken.emit();
        const who = this.everyone().find((c) => c.id === r.id);
        if (who) {
          this.open(who, true);
        }
      });
    });
  }

  protected initial(c: Combatant): string {
    return combatantInitial(c.label);
  }

  protected npc(c: Combatant): boolean {
    return !isPlayer(c) && !isCreature(c);
  }

  protected creature(c: Combatant): boolean {
    return isCreature(c);
  }

  protected open(c: Combatant, fromMenu = false): void {
    this.fromMenu = fromMenu;
    this.refusal.set(null);
    this.asked.update((n) => n + 1);
    this.opened.set(c);
  }

  protected close(): void {
    const c = this.editing();
    this.opened.set(null);
    if (!c) {
      return;
    }
    if (this.fromMenu) {
      this.backToMenu.emit(c.id);
    }
    const selector = this.fromMenu ? `[data-more="${c.id}"]` : `[data-row="${c.id}"]`;
    const root: ParentNode = this.fromMenu ? this.document : this.host.nativeElement;
    afterNextRender(() => root.querySelector<HTMLButtonElement>(selector)?.focus(), {
      injector: this.injector,
    });
  }

  protected async save(draft: WhereDraft): Promise<void> {
    const c = this.editing();
    if (!c || this.saving()) {
      return;
    }
    const before = new Set(c.besideIds);
    const same =
      draft.cover === c.coverMark &&
      draft.besideIds.length === before.size &&
      draft.besideIds.every((id) => before.has(id));
    if (same) {
      this.close();
      return;
    }
    // The names are taken now: the stream may drop one of them before the refusal arrives.
    const names = new Map(this.others().map((o) => [o.id, o.label]));
    this.saving.set(true);
    this.refusal.set(null);
    try {
      this.state().apply(
        await this.api.moves.setCover(
          this.campaignId(),
          this.encounterId(),
          c.id,
          draft.cover,
          draft.besideIds,
        ),
      );
      this.close();
    } catch (err) {
      this.refusal.set(await this.explain(err, draft, names));
    } finally {
      this.saving.set(false);
    }
  }

  /** Reads the combat again, then says who of the ticked ones left it, or else what the app says of the error. */
  private async explain(
    err: unknown,
    draft: WhereDraft,
    names: ReadonlyMap<string, string>,
  ): Promise<SaveRefusal> {
    const state = this.state();
    try {
      const ticket = state.beginRead();
      state.applyRead(ticket, await this.api.turn.get(this.campaignId()));
    } catch {
      // The stream's next read brings it.
    }
    const standing = new Set(
      (state.encounter()?.combatants ?? []).filter((o) => !o.defeated).map((o) => o.id),
    );
    const gone = draft.besideIds.filter((id) => !standing.has(id)).map((id) => names.get(id) ?? '');
    return gone.length
      ? {
          title: 'Não deu para salvar.',
          text: `${listNames(gone)} ${gone.length > 1 ? 'saíram' : 'saiu'} do combate. Confira a lista e salve de novo.`,
        }
      : { title: '', text: combatErrorMessage(err, 'salvar') };
  }
}
