import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterRenderEffect,
  computed,
  inject,
  input,
  linkedSignal,
  output,
  untracked,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { type Combatant, CoverDegree } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatantInitial, isPlayer } from '../../../../core/combat/combat-view';
import { isCreature } from '../../../../core/combat/creature-names';
import { coverMark } from '../../../../core/combat/cover';
import { ChoiceRow, type Choice } from '../../../../shared/choice-row/choice-row';
import { CombatantToken } from '../../../../shared/combatant-token/combatant-token';
import { CheckRow } from '../../../../shared/form-fields/check-row';
import { HiddenTag } from './hidden-tag';
import {
  NO_CHANGES,
  type WhereChanges,
  coverOf,
  keptFor,
  tickedOf,
  withCover,
  withTick,
} from './where-changes';

let nextId = 0;

const COVERS: readonly Choice<CoverDegree>[] = [
  { value: CoverDegree.NONE, label: 'Sem' },
  { value: CoverDegree.HALF, label: 'Meia' },
  { value: CoverDegree.THREE_QUARTERS, label: 'Três quartos' },
  { value: CoverDegree.TOTAL, label: 'Total' },
];

const FOLLOWS: Readonly<Partial<Record<CoverDegree, string>>> = {
  [CoverDegree.NONE]: 'Sem cobertura.',
  [CoverDegree.HALF]: 'Meia cobertura: +2 na CA e em Destreza.',
  [CoverDegree.THREE_QUARTERS]: 'Três quartos: +5 na CA e em Destreza.',
  [CoverDegree.TOTAL]: 'Total: não dá para mirar.',
};

/** What "Salvar" sends: the cover and the whole list of who is beside them. */
export interface WhereDraft {
  readonly cover: CoverDegree;
  readonly besideIds: readonly string[];
}

/** Why the server refused, in a sentence; `title` in bold before it, when there is one. */
export interface SaveRefusal {
  readonly title: string;
  readonly text: string;
}

/**
 * "Onde está": one combatant's cover and who stands within 5 ft of it, as the server says now with the master's changes on
 * top (`WhereChanges`), which stay until he saves or cancels.
 */
@Component({
  selector: 'app-where-editor',
  imports: [CheckRow, ChoiceRow, CombatantToken, HiddenTag, MatButtonModule, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './where-editor.html',
  styleUrl: './where-editor.scss',
})
export class WhereEditor {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  readonly who = input.required<Combatant>();
  /** The standing combatants of the other side. */
  readonly others = input.required<readonly Combatant[]>();
  readonly busy = input(false);
  /** Counts the times the editor was asked for: each one brings the focus to it, the same combatant included. */
  readonly asked = input(0);
  readonly refusal = input<SaveRefusal | null>(null);
  readonly save = output<WhereDraft>();
  readonly dismiss = output<void>();

  protected readonly id = `where-editor-${nextId++}`;
  protected readonly covers = COVERS;

  private readonly changes = linkedSignal<{ who: string; ids: string[] }, WhereChanges>({
    source: () => ({ who: this.who().id, ids: this.others().map((o) => o.id) }),
    computation: (now, before) =>
      before && before.source.who === now.who ? keptFor(before.value, now.ids) : NO_CHANGES,
  });
  protected readonly cover = computed(() => this.changes().cover ?? coverOf(this.who()));
  protected readonly ticked = computed(() => tickedOf(this.who(), this.changes()));
  private readonly whoId = computed(() => this.who().id);
  protected readonly follow = computed(() => FOLLOWS[this.cover()] ?? '');
  protected readonly swatch = computed(() => coverMark(this.cover()));
  protected readonly npc = computed(() => !isPlayer(this.who()) && !isCreature(this.who()));
  protected readonly creature = computed(() => isCreature(this.who()));
  protected readonly initial = computed(() => combatantInitial(this.who().label));

  constructor() {
    // The editor opens on the chosen cover, with its head at the top of the screen.
    afterRenderEffect(() => {
      this.whoId();
      this.asked();
      untracked(() => {
        const el = this.host.nativeElement;
        el.scrollIntoView?.({ block: 'start' });
        el.querySelector<HTMLElement>('[role="radio"][aria-checked="true"]')?.focus();
      });
    });
  }

  protected chooseCover(cover: CoverDegree): void {
    this.changes.set(withCover(this.changes(), this.who(), cover));
  }

  protected toggle(id: string, on: boolean): void {
    this.changes.set(withTick(this.changes(), this.who(), id, on));
  }

  protected cancel(): void {
    if (!this.busy()) {
      this.dismiss.emit();
    }
  }

  protected submit(): void {
    if (this.busy()) {
      return;
    }
    const ticked = this.ticked();
    this.save.emit({
      cover: this.cover(),
      besideIds: this.others()
        .filter((o) => ticked.has(o.id))
        .map((o) => o.id),
    });
  }
}
