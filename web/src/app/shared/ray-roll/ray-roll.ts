import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterNextRender,
  computed,
  input,
  linkedSignal,
  output,
  viewChildren,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { parseSum, typedTotal } from '../../core/combat/combat-dice';
import { CombatantToken } from '../combatant-token/combatant-token';

let nextId = 0;

const D20 = 20;

/** One ray (an attack roll of a spell with several): its identity (the same while it stays on its target), its number and the
 * target it goes to, with that target's token. */
export interface RayRow {
  readonly id: string;
  readonly number: number;
  readonly targetName: string;
  readonly token: { readonly initial: string; readonly npc: boolean; readonly creature: boolean };
}

/** One d20 a ray, or two, of which the higher or the lower counts. */
export type RayDice = 'one' | 'higher' | 'lower';

interface Field {
  readonly key: string;
  readonly label: string;
  readonly text: string;
  readonly face: number | null;
  readonly bad: boolean;
}

/**
 * The d20 of each ray, typed from physical dice (RN-18): one row for each ray, with its target, its field (two with
 * advantage or disadvantage, in the order the dice came) and its own total, and one button for all of them. There is no
 * total of the cast: each ray hits or misses by itself. A button placed beside the confirm takes `rayBack`, one under
 * it `rayLink`.
 */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-ray-roll',
  imports: [CombatantToken, MatButtonModule, MatIconModule],
  templateUrl: './ray-roll.html',
  styleUrl: './ray-roll.scss',
})
export class RayRoll {
  readonly rays = input.required<readonly RayRow[]>();
  /** How many rays the spell makes, when not all of them have a row yet. */
  readonly total = input<number | null>(null);
  readonly modifier = input(0);
  readonly dice = input<RayDice>('one');
  readonly spellName = input.required<string>();
  readonly confirmLabel = input.required<string>();
  /** Why the faces cannot be sent yet for a reason outside this piece; it takes the place of the missing d20's sentence. */
  readonly blocked = input('');
  readonly busy = input(false);
  /** The first field takes the focus as the rows open. */
  readonly focusFirst = input(false);

  /** The faces of each ray, in the order of the rows. */
  readonly confirmed = output<number[][]>();

  protected readonly id = `ray-roll-${nextId++}`;
  private readonly inputs = viewChildren<ElementRef<HTMLInputElement>>('field');

  /** What was typed, by field: a new mode empties it all, and a ray that leaves takes its own fields. */
  private readonly texts = linkedSignal<
    { dice: RayDice; ids: ReadonlySet<string> },
    Readonly<Record<string, string>>
  >({
    source: () => ({ dice: this.dice(), ids: new Set(this.rays().map((r) => r.id)) }),
    computation: (now, before) => {
      if (!before || before.source.dice !== now.dice) {
        return {};
      }
      return Object.fromEntries(
        Object.entries(before.value).filter(([key]) =>
          now.ids.has(key.slice(0, key.lastIndexOf(':'))),
        ),
      );
    },
  });

  private readonly perRay = computed(() => (this.dice() === 'one' ? 1 : 2));
  protected readonly heading = computed(() => {
    const n = (this.total() ?? this.rays().length) * this.perRay();
    const mod = this.modifier();
    return `Role ${n}d20 para ${this.spellName()} (${mod < 0 ? '−' : '+'}${Math.abs(mod)})`;
  });
  protected readonly hint = computed(() =>
    this.dice() === 'one'
      ? 'Um d20 para cada raio, na ordem dos raios (1 a 20 cada).'
      : 'Dois d20 para cada raio, na ordem em que saíram (1 a 20 cada).',
  );

  protected readonly rows = computed(() => {
    const texts = this.texts();
    const two = this.perRay() === 2;
    return this.rays().map((ray) => {
      const fields: Field[] = Array.from({ length: this.perRay() }, (_, i) => {
        const key = `${ray.id}:${i}`;
        const text = texts[key] ?? '';
        const face = parseSum(text, 1, D20);
        const which = two ? `${i === 0 ? 'Primeiro' : 'Segundo'} d20` : 'd20';
        return {
          key,
          label: `${which} do raio ${ray.number}, ${ray.targetName}`,
          text,
          face,
          bad: text.trim() !== '' && face === null,
        };
      });
      const faces = fields.every((f) => f.face !== null) ? fields.map((f) => f.face!) : null;
      return {
        ray,
        fields,
        faces,
        bad: fields.some((f) => f.bad),
        line: faces ? this.line(faces) : '1 a 20',
      };
    });
  });

  private line(faces: readonly number[]): string {
    const dice = this.dice();
    const face = dice === 'lower' ? Math.min(...faces) : Math.max(...faces);
    const mod = this.modifier();
    const sum = mod === 0 ? `${face}` : typedTotal(face, mod);
    return dice === 'one' ? sum : `Conta o ${dice === 'lower' ? 'menor' : 'maior'}: ${sum}`;
  }

  /** "Falta o d20 do raio 3." or "Faltam o d20 do raio 2 e o do raio 3.". */
  private readonly missingText = computed(() => {
    const missing = this.rows()
      .filter((r) => !r.faces)
      .map((r) => r.ray.number);
    if (!missing.length) {
      return '';
    }
    const [first, ...rest] = missing;
    if (!rest.length) {
      return `Falta o d20 do raio ${first}.`;
    }
    const names = [`o d20 do raio ${first}`, ...rest.map((n) => `o do raio ${n}`)];
    return `Faltam ${names.slice(0, -1).join(', ')} e ${names[names.length - 1]}.`;
  });
  protected readonly reason = computed(() => this.blocked() || this.missingText());

  constructor() {
    afterNextRender(() => {
      if (this.focusFirst()) {
        this.inputs()[0]?.nativeElement.focus();
      }
    });
  }

  protected onType(key: string, event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.texts.update((t) => ({ ...t, [key]: value }));
  }

  protected send(): void {
    if (!this.reason() && !this.busy()) {
      this.confirmed.emit(this.rows().map((r) => r.faces!));
    }
  }

  /** Enter in a field: on to the next one, and from the last to the confirm. */
  protected next(event: Event): void {
    event.preventDefault();
    const all = this.inputs().map((i) => i.nativeElement);
    const at = all.indexOf(event.target as HTMLInputElement);
    if (all[at + 1]) {
      all[at + 1].focus();
    } else {
      this.send();
    }
  }
}
