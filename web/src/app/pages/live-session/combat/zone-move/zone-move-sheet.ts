import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { CombatClient } from '../../../../core/combat/combat-client';
import type { Square } from '../../../../core/combat/combat-grid';
import type { CombatState } from '../../../../core/combat/combat-state';
import { zoneMoveError } from '../../../../core/combat/zone-errors';
import { combatSubject, RULE_CANCELLED } from '../../../../core/combat/rule-warning';
import {
  zoneMoveCost,
  zoneMovePreview,
  zoneMoveTitle,
  zoneRangeText,
} from '../../../../core/combat/zone-move';
import { metersText } from '../../../../core/units';
import { ZoneMoveMap } from '../../../../shared/area-picker/zone-move-map';
import { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import { injectSheet } from '../../../../shared/sheet/sheet-host';
import { SheetFrame } from '../../../../shared/sheet/sheet-frame/sheet-frame';
import type { CastMapData } from '../cast-sheet/cast-sheet';

/** What the page hands the move picker of a zone. */
export interface ZoneMoveSheetData {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly zoneId: string;
  /** Who moves: the caster's player, the master acting for the caster ("Agir por"), or the master on his own. */
  readonly mover: 'player' | 'actFor' | 'master';
  readonly map: CastMapData;
  readonly state: CombatState;
}

/**
 * "Mover o Raio Lunar" (B6-04): the picker of where a zone that moves by an action goes, a bottom sheet on a phone and a
 * dialog from a tablet up. The map shows the current footprint dimmed and the new one; the words under it give the distance
 * and, where a range holds, whether it is in range. "Mover a zona" is the one filled button and stays off until a square
 * other than the current one is picked, in range for a player; the master acting for the caster may go past the range, and
 * the server's warning asks him once. The call carries one idempotency key per attempt (the client's keyed helper
 * renews it after a move worked); the sheet closes on success and says the server's refusal in place.
 */
@Component({
  selector: 'app-zone-move-sheet',
  imports: [MatButtonModule, MatIconModule, SheetFrame, ZoneMoveMap],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './zone-move-sheet.html',
  styleUrl: './zone-move-sheet.scss',
})
export class ZoneMoveSheet {
  private readonly api = inject(CombatClient);
  private readonly sheet = injectSheet<ZoneMoveSheetData, boolean>();
  private readonly warning = inject(MasterWarning);
  protected readonly data = this.sheet.data;
  /** The master sees the hidden creatures, as in every sheet he acts for a character with. */
  protected readonly master = this.data.mover !== 'player';
  protected readonly inSheet = this.sheet.inSheet;

  protected readonly picked = signal<Square | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected readonly zone = computed(
    () => this.data.state.encounter()?.zones.find((z) => z.id === this.data.zoneId) ?? null,
  );
  protected readonly combatants = computed(() => this.data.state.encounter()?.combatants ?? []);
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
    if (this.data.mover === 'master') {
      return `Para onde? Sem limite de alcance e sem gastar ${cost}${of}. As setas movem o quadrado.`;
    }
    return `Para onde? Até ${metersText(this.rangeFt())} do ponto atual. Gasta ${cost}${of}. As setas movem o quadrado.`;
  });
  private readonly preview = computed(() => {
    const zone = this.zone();
    const at = this.picked();
    const limit = { rangeFt: this.rangeFt(), warnsBeyond: this.warnsBeyond };
    return zone && at ? zoneMovePreview(zone, at, limit) : null;
  });
  protected readonly summary = computed(() => {
    const p = this.preview();
    return p ? { text: p.text, range: zoneRangeText(p, this.rangeFt()), refused: p.refused } : null;
  });
  /** A square other than where the zone already is, and one the range allows. */
  protected readonly ready = computed(() => {
    const p = this.preview();
    return !!p && !p.refused && p.distanceFt > 0;
  });

  constructor() {
    effect(() => this.sheet.lock(this.busy()));
  }

  protected async move(): Promise<void> {
    const at = this.picked();
    if (this.busy() || !this.ready() || !at) {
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
      this.error.set(zoneMoveError(err, this.zone()?.moveRangeFt ?? 0));
    } finally {
      this.busy.set(false);
    }
  }

  /** Acting for the caster spends the caster's economy and may get the master's warning; the other moves go as they are. */
  private send(at: Square) {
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
