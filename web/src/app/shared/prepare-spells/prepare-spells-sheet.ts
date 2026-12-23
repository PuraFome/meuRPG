import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatIconModule } from '@angular/material/icon';

import {
  type AlwaysPreparedVm,
  type PreparedOptionVm,
  type PreparedRefusal,
  type PreparedSheetVm,
  PreparedSpellsClient,
  preparedRefusal,
} from '../../core/characters/prepared-spells';
import type { PickItem } from '../../core/levelup/levelup-flow';
import { slotLevelLabel } from '../../core/play/vitals';
import { ChoiceList } from '../choice-list/choice-list';
import { SheetFrame } from '../sheet/sheet-frame/sheet-frame';
import { injectSheet, openSheet } from '../sheet/sheet-host';
import { openSpellDetails } from '../spell-details/open-spell-details';

/** What the opener says once the sheet closed with `'saved'`, also when the list is the one it was. */
export const PREPARED_SAVED = 'Magias preparadas salvas.';

export interface PrepareSpellsData {
  readonly campaignId: string;
  readonly characterId: string;
  readonly characterName: string;
  /** The master changes another's list at any time, and the foot says it spends no window. */
  readonly isMaster: boolean;
}

/**
 * Opens "Preparar magias" (the master's: "Preparar magias · Jabuti"): a bottom sheet on a phone, a 480 px dialog from a
 * tablet up. It answers `'saved'` once the list was saved. Who may open it is `Character.can_prepare_spells`.
 */
export function openPrepareSpells(
  dialog: MatDialog,
  bottomSheet: MatBottomSheet,
  data: PrepareSpellsData,
) {
  return openSheet<PrepareSpellsSheet, PrepareSpellsData, 'saved'>(
    dialog,
    bottomSheet,
    PrepareSpellsSheet,
    { data, ariaLabel: titleOf(data), labelledBy: 'sheet-t', width: '480px', tall: true },
  );
}

const titleOf = (data: PrepareSpellsData) =>
  data.isMaster ? `Preparar magias · ${data.characterName}` : 'Preparar magias';

/** How many rows a level shows while there is room, besides the marked ones. */
const FIRST_ROWS = 4;

/** The subclass kinds that read "do Círculo da Terra"; any other name goes in parentheses. */
const WITH_DO = /^(Círculo|Domínio|Juramento|Colégio)\b/;

/** "Do Círculo da Terra." or "(Caçador)." */
export function alwaysSourceWords(sources: readonly string[]): string {
  const names = [...new Set(sources.filter((s) => s !== ''))];
  if (names.length === 0) {
    return '';
  }
  return names.every((n) => WITH_DO.test(n))
    ? `Do ${names.join(' e do ')}.`
    : `(${names.join(', ')}).`;
}

interface Level {
  readonly level: number;
  readonly title: string;
  readonly count: number;
  readonly items: readonly PickItem[];
  /** "Ver as outras N magias de 1º nível"; empty when nothing is hidden. */
  readonly more: string;
  readonly goesOn: string;
}

/**
 * The sheet "Preparar magias" (SRD 5.1: a class that prepares changes its list after a long rest): one list per spell
 * level with what is prepared, one search over all of them, the always-prepared spells folded and locked, and one save.
 */
@Component({
  selector: 'app-prepare-spells-sheet',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ChoiceList, MatButtonModule, MatIconModule, SheetFrame],
  templateUrl: './prepare-spells-sheet.html',
  styleUrl: './prepare-spells-sheet.scss',
})
export class PrepareSpellsSheet {
  private readonly client = inject(PreparedSpellsClient);
  private readonly dialog = inject(MatDialog);
  private readonly bottomSheet = inject(MatBottomSheet);
  private readonly sheet = injectSheet<PrepareSpellsData, 'saved'>();
  protected readonly data = this.sheet.data;
  protected readonly inSheet = this.sheet.inSheet;
  protected readonly title = titleOf(this.data);
  private readonly frame = viewChild.required(SheetFrame);

  protected readonly vm = signal<PreparedSheetVm | null>(null);
  protected readonly loadFailure = signal('');
  protected readonly saving = signal(false);
  protected readonly refusal = signal<PreparedRefusal | null>(null);
  /** The marked spells, never the always-prepared ones; in the order they were marked. */
  protected readonly marked = signal<ReadonlySet<string>>(new Set());
  /** What was marked at the start: those rows stay when unmarked, so nothing leaves from under the finger. */
  private readonly initial = signal<ReadonlySet<string>>(new Set());
  /** There is (or was) a free place: each level then also shows its first rows. */
  private readonly roomy = signal(false);
  private readonly expanded = signal<ReadonlySet<number>>(new Set());
  protected readonly alwaysOpen = signal(false);
  protected readonly query = signal('');
  private readonly concentratingKey = signal('');

  protected readonly subtitle = computed(() => {
    const vm = this.vm();
    if (!vm) {
      return '';
    }
    return this.data.isMaster
      ? `${vm.classLine} · o mestre troca a qualquer momento`
      : `${vm.characterName} · ${vm.classLine} · depois do descanso longo`;
  });

  protected readonly count = computed(() => {
    const limit = this.vm()?.limit ?? 0;
    const n = this.marked().size;
    const left = limit - n;
    return {
      strong: `${n} de ${limit} ${limit === 1 ? 'preparada' : 'preparadas'}.`,
      rest:
        left > 0
          ? `${left === 1 ? 'Falta' : 'Faltam'} ${left}.`
          : `Limite de ${limit}: desmarque uma para pôr outra.`,
      missing: left !== 0,
    };
  });

  protected readonly limit = computed(() => this.vm()?.limit ?? 0);
  protected readonly fullNote = computed(
    () => `Limite de ${this.limit()} ${this.limit() === 1 ? 'preparada' : 'preparadas'}`,
  );

  protected readonly always = computed(() => {
    const all = this.vm()?.always ?? [];
    return {
      n: all.length,
      source: alwaysSourceWords(all.map((a) => a.sourcePt)),
      items: all.map((a) => this.lockedItem(a)),
    };
  });

  protected readonly levels = computed<readonly Level[]>(() => {
    const options = this.vm()?.options ?? [];
    const marked = this.marked();
    const initial = this.initial();
    const roomy = this.roomy();
    const levels = [...new Set(options.map((o) => o.level))];
    return levels.map((level) => {
      const all = options.filter((o) => o.level === level);
      const shown = this.expanded().has(level)
        ? all
        : all.filter(
            (o, i) =>
              marked.has(o.key) ||
              initial.has(o.key) ||
              (roomy && (i < FIRST_ROWS || all.length <= FIRST_ROWS + 1)),
          );
      const n = all.filter((o) => marked.has(o.key)).length;
      const hidden = all.length - shown.length;
      const name = slotLevelLabel(level);
      return {
        level,
        title: name,
        count: n,
        items: shown.map((o) => this.item(o, o.schoolPt)),
        more:
          hidden === 0
            ? ''
            : hidden === 1
              ? `Ver a outra magia de ${name}`
              : `Ver as outras ${hidden} magias de ${name}`,
        goesOn: this.goesOn(all),
      };
    });
  });

  /** The matches of the search over every level, the always-prepared ones locked; `null` while there is no search. */
  protected readonly results = computed(() => {
    const q = this.query().trim().toLocaleLowerCase('pt-BR');
    const vm = this.vm();
    if (q === '' || !vm) {
      return null;
    }
    const always = new Set(vm.always.map((a) => a.key));
    const found = [...vm.options, ...vm.always]
      .filter((o) => o.namePt.toLocaleLowerCase('pt-BR').includes(q))
      .sort((a, b) => a.level - b.level || a.namePt.localeCompare(b.namePt, 'pt-BR'));
    return {
      items: found.map((o) =>
        always.has(o.key)
          ? this.lockedItem(o as AlwaysPreparedVm)
          : this.item(o, `${slotLevelLabel(o.level)} · ${o.schoolPt}`),
      ),
      goesOn: this.goesOn(found),
    };
  });

  constructor() {
    void this.load();
  }

  private item(o: PreparedOptionVm, lead: string): PickItem {
    return {
      key: o.key,
      name: o.namePt,
      sub: [lead, o.concentration ? 'concentração' : ''].filter(Boolean).join(' · '),
      ...(o.key === this.concentratingKey() ? { tag: 'Concentrando' } : {}),
    };
  }

  private lockedItem(a: AlwaysPreparedVm): PickItem {
    const item = this.item(a, `${slotLevelLabel(a.level)} · ${a.schoolPt}`);
    const tags = ['Sempre preparada', item.tag].filter(Boolean).join(' · ');
    return { ...item, tag: tags, locked: true };
  }

  /** "Raio Lunar continua até a concentração acabar.", when the spell concentrated on was taken out of the list. */
  private goesOn(shown: readonly PreparedOptionVm[]): string {
    const key = this.concentratingKey();
    const spell = shown.find((o) => o.key === key);
    return spell && this.initial().has(key) && !this.marked().has(key)
      ? `${spell.namePt} continua até a concentração acabar.`
      : '';
  }

  protected async load(): Promise<void> {
    const { campaignId, characterId } = this.data;
    this.loadFailure.set('');
    try {
      const [vm, concentrating] = await Promise.all([
        this.client.load(campaignId, characterId),
        this.client.concentrating(campaignId, characterId),
      ]);
      const locked = new Set(vm.always.map((a) => a.key));
      const marked = new Set(vm.stored.filter((k) => !locked.has(k)));
      this.concentratingKey.set(concentrating);
      this.initial.set(marked);
      this.marked.set(marked);
      this.roomy.set(marked.size < vm.limit);
      this.vm.set(vm);
    } catch (err) {
      this.loadFailure.set(preparedRefusal(err).text);
    }
  }

  protected toggle(key: string): void {
    const next = new Set(this.marked());
    if (next.delete(key)) {
      this.roomy.set(true);
    } else if (next.size < this.limit()) {
      next.add(key);
    }
    this.marked.set(next);
  }

  protected openLevel(level: number): void {
    this.expanded.update((e) => new Set(e).add(level));
  }

  protected search(event: Event): void {
    this.query.set((event.target as HTMLInputElement).value);
  }

  protected describe(item: PickItem): void {
    openSpellDetails(
      this.dialog,
      this.bottomSheet,
      { namePt: item.name, load: () => this.client.details(this.data.campaignId, item.key) },
      true,
    );
  }

  protected close(): void {
    if (!this.saving()) {
      this.sheet.close();
    }
  }

  protected async save(): Promise<void> {
    const vm = this.vm();
    if (!vm || this.saving()) {
      return;
    }
    // The stored order is kept (the always-prepared stored ones too); what was added comes after.
    const marked = this.marked();
    const locked = new Set(vm.always.map((a) => a.key));
    const keys = [
      ...vm.stored.filter((k) => marked.has(k) || locked.has(k)),
      ...[...marked].filter((k) => !vm.stored.includes(k)),
    ];
    this.saving.set(true);
    this.refusal.set(null);
    this.sheet.lock(true);
    try {
      await this.client.save(this.data.campaignId, this.data.characterId, keys, vm.revision);
      this.sheet.lock(false);
      this.sheet.close('saved');
    } catch (err) {
      const refusal = preparedRefusal(err, (key) => vm.options.find((o) => o.key === key)?.namePt);
      if (refusal.kind === 'stale') {
        await this.reread(vm);
      }
      this.sheet.lock(false);
      this.saving.set(false);
      this.refusal.set(refusal);
      this.frame().scrollToTop();
    }
  }

  /** Nothing was saved on a stale revision: the sheet is read again and the marks stay, to check and save once more. */
  private async reread(before: PreparedSheetVm): Promise<void> {
    try {
      const vm = await this.client.load(this.data.campaignId, this.data.characterId);
      const offered = new Set(vm.options.map((o) => o.key));
      const was = new Set(before.options.map((o) => o.key));
      this.marked.update((m) => new Set([...m].filter((k) => offered.has(k) || !was.has(k))));
      this.vm.set(vm);
    } catch {
      // The sheet keeps what it had; saving again answers the same and tries again.
    }
  }
}
