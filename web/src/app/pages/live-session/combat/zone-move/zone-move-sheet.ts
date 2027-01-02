import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { AreaPlacement } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { seenText } from '../../../../core/combat/area-text';
import { CombatClient } from '../../../../core/combat/combat-client';
import type { Square } from '../../../../core/combat/combat-grid';
import type { CombatState } from '../../../../core/combat/combat-state';
import { isPlayer } from '../../../../core/combat/combat-view';
import { isCreature } from '../../../../core/combat/creature-names';
import { zoneMoveError, zoneMoveListError } from '../../../../core/combat/zone-errors';
import {
  zoneMoveList,
  zoneMoveListSpec,
  type ZoneMover,
} from '../../../../core/combat/zone-move-list';
import { movesAsSphere, sphereAbility, sphereMoveView } from '../../../../core/combat/sphere-move';
import { SphereMovePreview } from '../../../../core/combat/sphere-move-preview';
import { combatSubject, RULE_CANCELLED } from '../../../../core/combat/rule-warning';
import {
  zoneMoveCost,
  zoneMovePreview,
  zoneMoveTitle,
  zoneRangeText,
} from '../../../../core/combat/zone-move';
import type { ZoneMoveTarget } from '../../../../core/combat/zone-move-target';
import { NEAR_FT } from '../../../../core/combat/zone-pattern';
import { metersText } from '../../../../core/units';
import { tokensOn } from '../../../../shared/area-picker/area-moves';
import { ZoneMoveMap } from '../../../../shared/area-picker/zone-move-map';
import { PHONE_QUERY, mediaQuery } from '../../../../shared/map-view/media-query';
import { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import { injectSheet } from '../../../../shared/sheet/sheet-host';
import { SheetFrame } from '../../../../shared/sheet/sheet-frame/sheet-frame';
import type { CastMapData } from '../cast-sheet/cast-sheet';
import { CastTargets } from '../cast-sheet/cast-targets';
import { MoveSummary } from './move-summary';
import { sheetSends } from '../../../../shared/sheet/turn-standing';

/** What the page hands the move picker of a zone. */
export interface ZoneMoveSheetData {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly zoneId: string;
  /** Who moves: the caster's player, the master acting for the caster ("Agir por"), or the master on his own. */
  readonly mover: ZoneMover;
  /** `null` in a combat without a map: the sheet lists who is in the new area. */
  readonly map: CastMapData | null;
  readonly state: CombatState;
}

/**
 * "Mover o Raio Lunar" (B6-04): the picker of where a zone that moves by an action goes, a bottom sheet on a phone and a
 * dialog from a tablet up. The map shows the current footprint dimmed and the new one; the words under it give the distance
 * and, where a range holds, whether it is in range. "Mover a zona" is the one filled button and stays off until a square
 * other than the current one is picked, in range for a player; the master acting for the caster may go past the range, and
 * the server's warning asks him once. The call carries one idempotency key per attempt (the client's keyed helper
 * renews it after a move worked); the sheet closes on success and says the server's refusal in place.
 *
 * Flaming Sphere asks the server where it stops and whom it hits at each pick (`SphereMovePreview`, `sphere-move.ts`); without
 * a map its list names the one creature hit, or nobody.
 *
 * In a combat without a map (`data.map` null) a list of combatants stands in the map's place (`zone-move-list.ts`): those
 * inside now come marked, a line at the foot says what the move does, and the filled button is off only while busy.
 */
@Component({
  selector: 'app-zone-move-sheet',
  imports: [CastTargets, MatButtonModule, MatIconModule, SheetFrame, MoveSummary, ZoneMoveMap],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './zone-move-sheet.html',
  styleUrl: './zone-move-sheet.scss',
})
export class ZoneMoveSheet {
  private readonly api = inject(CombatClient);
  private readonly sheet = injectSheet<ZoneMoveSheetData, boolean>();
  private readonly warning = inject(MasterWarning);
  protected readonly data = this.sheet.data;
  /** The master's map shows the hidden creatures, as in every sheet he acts for a character with; the list has its own rule. */
  protected readonly master = this.data.mover !== 'player';
  protected readonly inSheet = this.sheet.inSheet;

  private readonly injector = inject(Injector);
  private readonly gone = viewChild<ElementRef<HTMLElement>>('gone');

  protected readonly picked = signal<Square | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected readonly zone = computed(
    () => this.data.state.encounter()?.zones.find((z) => z.id === this.data.zoneId) ?? null,
  );
  protected readonly combatants = computed(() => this.data.state.encounter()?.combatants ?? []);
  private readonly revision = computed(() => this.data.state.encounter()?.revision);
  protected readonly title = computed(() => {
    return zoneMoveTitle(this.zone()?.spellNamePt ?? '');
  });
  /** The range that holds whoever moves, in feet; 0 for the master's own move. */
  protected readonly rangeFt = computed(() =>
    this.data.mover === 'master' ? 0 : (this.zone()?.moveRangeFt ?? 0),
  );
  protected readonly warnsBeyond = this.data.mover === 'actFor';
  protected readonly subtitle = computed(() => {
    const zone = this.zone();
    const of = zone?.ownerLabel ? ` de ${zone.ownerLabel}` : '';
    const cost = zone && zoneMoveCost(zone) === 'bonus' ? 'a ação bônus' : 'a ação';
    if (this.data.map && this.data.mover === 'master') {
      return `Sem limite de alcance e sem gastar ${cost}${of}.`;
    }
    return `Até ${metersText(this.rangeFt())} do ponto atual. Gasta ${cost}${of}.`;
  });
  private readonly preview = computed(() => {
    const zone = this.zone();
    const at = this.picked();
    const limit = { rangeFt: this.rangeFt(), warnsBeyond: this.warnsBeyond };
    return zone && at ? zoneMovePreview(zone, at, limit) : null;
  });
  protected readonly summary = computed(() => {
    const p = this.preview();
    if (!p) {
      return null;
    }
    const range = zoneRangeText(p, this.rangeFt());
    const test = 'Quem fica na nova área faz o teste na primeira vez que estiver ali num turno.';
    return {
      strong: p.text,
      lines: range && !p.refused ? [range, test] : [test],
      warning: null,
    };
  });
  protected readonly sphere = computed(() => movesAsSphere(this.zone()));
  /** Where the sphere stops, as the server says; used only for the sphere on a map. */
  protected readonly rolls = new SphereMovePreview(
    (to) =>
      this.api.casts.previewSpellZoneMove(
        this.data.campaignId,
        this.data.encounterId,
        this.data.zoneId,
        to,
        this.data.mover === 'actFor',
      ),
    () => this.zone()?.moveRangeFt ?? 0,
    () => (this.sphere() ? 'a esfera' : undefined),
  );
  protected readonly rolled = computed(() => {
    const zone = this.zone();
    return zone && this.sphere()
      ? sphereMoveView({
          zone,
          picked: this.picked(),
          answer: this.rolls.answer(),
          combatants: this.combatants(),
          rangeFt: this.rangeFt(),
          warnsBeyond: this.warnsBeyond,
        })
      : null;
  });
  protected readonly phone = mediaQuery(PHONE_QUERY);
  /** Why the server's preview refuses the square picked, for any area. */
  protected readonly refused = computed(() => this.rolls.error() || (this.rolled()?.refusal ?? ''));
  /** The server's answer the map draws and the line counts: none once it refuses the square. */
  protected readonly answer = computed(() => (this.refused() ? null : this.rolls.answer()));
  /** The line over the buttons of a phone: the refusal, else who the reader sees where the server's preview puts the area,
   * or near the sphere. */
  protected readonly seen = computed(() => {
    if (this.refused()) {
      return this.refused();
    }
    const answer = this.answer();
    const m = this.data.map;
    const near = this.sphere();
    const targets =
      answer &&
      m &&
      tokensOn(near ? answer.nearSquares : answer.squares, {
        combatants: () => this.combatants().filter((c) => !c.defeated),
        master: () => this.master,
        columns: () => m.columns,
        rows: () => m.rows,
      });
    const words = targets && { targets };
    return seenText(words, this.rolls.asking(), AreaPlacement.POINT, near ? NEAR_FT : 0);
  });
  /** A square other than where the zone already is, and one the range allows; for the sphere, one it moves to or hits. */
  protected readonly ready = computed(() => {
    const rolled = this.rolled();
    if (rolled) {
      return rolled.ready && !this.preview()?.refused;
    }
    const p = this.preview();
    return !!p && !p.refused && p.distanceFt > 0 && !this.refused();
  });

  protected readonly spec = computed(() => {
    const zone = this.zone();
    return zoneMoveListSpec(zone?.spellKey ?? '', zone ? sphereAbility(zone) : '');
  });
  /** The list in the map's place; `null` with a map or once the zone is gone. */
  protected readonly list = computed(() => {
    const zone = this.zone();
    return !this.data.map && zone ? zoneMoveList(zone, this.combatants(), this.data.mover) : null;
  });
  /** What the reader marked; `null` until the first tap, which starts from who is inside. */
  private readonly marked = signal<readonly string[] | null>(null);
  protected readonly chosen = computed(() => {
    const list = this.list();
    const ids = this.marked() ?? list?.start ?? [];
    const marked = ids.filter((id) => list?.rows.some((r) => r.id === id && !r.blocked));
    // A choice of one with a row for nobody goes back to it when the one chosen leaves.
    return marked.length === 0 && this.spec().none ? [''] : marked;
  });
  /** The names of the combatants marked. */
  private readonly chosenNames = computed(() =>
    this.chosen().flatMap((id) => this.combatants().find((c) => c.id === id)?.label ?? []),
  );
  protected readonly status = computed(() => this.spec().status(this.chosenNames()));
  protected readonly npcs = computed(
    () => new Set(this.combatants().flatMap((c) => (isPlayer(c) ? [] : [c.id]))),
  );
  protected readonly creatures = computed(
    () => new Set(this.combatants().flatMap((c) => (isCreature(c) ? [c.id] : []))),
  );
  /** A map waits for a square; a list may always be sent, with nobody too. */
  protected readonly off = computed(() => this.busy() || (!!this.data.map && !this.ready()));
  protected readonly confirmText = computed(() => {
    if (!this.data.map) {
      return this.spec().button(this.chosenNames());
    }
    return this.rolled()?.rammed ? 'Mover e bater' : 'Mover a zona';
  });

  constructor() {
    sheetSends(
      () => this.busy(),
      () => this.close(),
    );
    effect(() => this.sheet.lock(this.busy()));
    // The combat changed under the sheet, or the screen became or stopped being a phone's: the square is asked about again.
    effect(() => {
      this.revision();
      this.asks();
      untracked(() => this.askAgain());
    });
    // The zone ended under the sheet, and what had the focus went with it.
    effect(() => {
      if (!this.zone()) {
        afterNextRender(() => this.gone()?.nativeElement.focus(), { injector: this.injector });
      }
    });
  }

  /** A square picked on the map: the server is asked about it where it is asked at all, and the last answer is dropped. */
  protected pick(square: Square): void {
    this.picked.set(square);
    if (this.asks()) {
      this.error.set('');
    }
    this.askRoll(square);
  }

  private askRoll(square: Square): void {
    const p = this.preview();
    void this.rolls.ask(this.asks() && p && !p.refused && p.distanceFt > 0 ? square : null);
  }

  private askAgain(): void {
    const at = this.picked();
    if (at && !this.busy()) {
      this.askRoll(at);
    }
  }

  /** The sphere always asks where it stops; another area only for a phone's line. */
  private asks(): boolean {
    return this.sphere() || this.phone();
  }

  protected toggle(id: string): void {
    const now = this.chosen();
    if (this.list()?.rule.kind === 'single') {
      this.marked.set([id]);
      return;
    }
    this.marked.set(now.includes(id) ? now.filter((x) => x !== id) : [...now, id]);
  }

  protected async move(): Promise<void> {
    const at = this.data.map ? (this.ready() ? this.picked() : null) : this.listed();
    if (this.busy() || !at) {
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const res = await this.send(at);
      if (res !== RULE_CANCELLED) {
        this.data.state.apply(res);
        this.sheet.close(true);
      }
    } catch (err) {
      const words = this.data.map ? zoneMoveError : zoneMoveListError;
      const subject = this.sphere() ? 'a esfera' : undefined;
      this.error.set(words(err, this.zone()?.moveRangeFt ?? 0, subject));
    } finally {
      this.busy.set(false);
    }
  }

  /** What the list sends: the creature the sphere hits, or who is in the new area. */
  private listed(): ZoneMoveTarget | null {
    if (!this.list()) {
      return null;
    }
    return this.sphere() ? { rammedId: this.chosen()[0] ?? '' } : this.chosen();
  }

  /** Acting for the caster spends the caster's economy and may get the master's warning; the other moves go as they are. */
  private send(at: ZoneMoveTarget) {
    const { campaignId, encounterId, zoneId } = this.data;
    if (this.data.mover !== 'actFor') {
      return this.api.casts.moveSpellZone(campaignId, encounterId, zoneId, at);
    }
    const zone = this.zone();
    return this.warning.send(
      () =>
        combatSubject(
          this.data.state.encounter(),
          zone?.ownerCombatantId ?? '',
          zone?.spellNamePt ?? '',
        ),
      '',
      (rules) => this.api.casts.moveSpellZone(campaignId, encounterId, zoneId, at, true, rules),
    );
  }

  protected close(): void {
    if (!this.busy()) {
      this.sheet.close(false);
    }
  }
}
