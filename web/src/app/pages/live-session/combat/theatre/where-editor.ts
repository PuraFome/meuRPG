import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  afterNextRender,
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
 * "Onde está": one combatant's cover and who stands within 5 ft of it. The draft starts from what the server says when the
 * editor opens and is not touched by a later read of the combat: what the master ticked stays until he saves or cancels.
 */
@Component({
  selector: 'app-where-editor',
  imports: [CheckRow, ChoiceRow, CombatantToken, MatButtonModule, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './where-editor.html',
  styleUrl: './where-editor.scss',
})
export class WhereEditor {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  readonly who = input.required<Combatant>();
  /** The standing combatants of the other side. */
  readonly others = input.required<readonly Combatant[]>();
  readonly busy = input(false);
  readonly refusal = input<SaveRefusal | null>(null);
  readonly save = output<WhereDraft>();
  readonly dismiss = output<void>();

  protected readonly id = `where-editor-${nextId++}`;
  protected readonly covers = COVERS;

  protected readonly cover = linkedSignal<string, CoverDegree>({
    source: () => this.who().id,
    computation: () =>
      untracked(() => {
        const mark = this.who().coverMark;
        return mark === CoverDegree.UNSPECIFIED ? CoverDegree.NONE : mark;
      }),
  });
  protected readonly ticked = linkedSignal<string, ReadonlySet<string>>({
    source: () => this.who().id,
    computation: () => untracked(() => new Set(this.who().besideIds)),
  });
  protected readonly follow = computed(() => FOLLOWS[this.cover()] ?? '');
  protected readonly swatch = computed(() => coverMark(this.cover()));
  protected readonly npc = computed(() => !isPlayer(this.who()) && !isCreature(this.who()));
  protected readonly creature = computed(() => isCreature(this.who()));
  protected readonly initial = computed(() => combatantInitial(this.who().label));

  constructor() {
    // The editor opens on the chosen cover, with its head at the top of the screen.
    afterNextRender(
      () => {
        const el = this.host.nativeElement;
        el.scrollIntoView?.({ block: 'nearest' });
        el.querySelector<HTMLElement>('[role="radio"][aria-checked="true"]')?.focus();
      },
      { injector: this.injector },
    );
  }

  protected toggle(id: string, on: boolean): void {
    const next = new Set(this.ticked());
    if (on) {
      next.add(id);
    } else {
      next.delete(id);
    }
    this.ticked.set(next);
  }

  protected submit(): void {
    const ticked = this.ticked();
    this.save.emit({
      cover: this.cover(),
      besideIds: this.others()
        .filter((o) => ticked.has(o.id))
        .map((o) => o.id),
    });
  }
}
