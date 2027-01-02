import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type {
  Combatant,
  PreviewSpellZoneMoveResponse,
  SpellZone,
} from '../../../gen/meurpg/play/v1/combat_pb';
import type { Square } from '../../core/combat/combat-grid';
import { DFT_PER_FOOT } from '../../core/combat/teleport-pick';
import { zoneMovePreview, zoneRangeText, zoneSquareSpoken } from '../../core/combat/zone-move';
import { NEAR_FT } from '../../core/combat/zone-pattern';
import type { MapLayers } from '../../core/maps/layers';
import { fightWindow, type Vision } from '../../core/maps/vision';
import { metersFixed, metersText } from '../../core/units';
import { CombatMap, type Chosen, type CombatMapImage, type Reach } from '../combat-map/combat-map';
import { frameOf, keptIn } from '../combat-map/map-window';
import { ZoneSwatch } from '../combat-map/zone-layer/zone-swatch';
import { holdsToken } from './area-moves';
import { nearPaths } from './area-near';
import { AreaNudge } from './area-nudge';
import { AreaOverlay } from './area-overlay';
import { AreaWindow } from './area-window';
import { NearOverlay } from './near-overlay';

let nextId = 0;

/**
 * Where a spell zone that moves goes ("Mover o Raio Lunar"), picked on the battle map the way a teleport square is: the zone's
 * current footprint stays drawn dimmed ("Ponto atual"), the footprint it would have around the picked square is the preview
 * (the server's `answer` where there is one, which a phone asks for any area; else open floor, which the server cuts on commit; the
 * sphere is drawn where the answer says it stops), and the dashed ring is the range of the caster's move. A `rangeFt` of 0 holds nobody (the master's own move); with `warnsBeyond` a square past the ring can be picked.
 *
 * - **Phone:** the map is the window of `app-area-window`; a square with a creature is picked too, framed, its diamond in the corner.
 * - **Pointer:** a click on a square picks it; one the range refuses is drawn as such and says why.
 * - **Keyboard:** the map is one focus stop; the arrows move the square (the first one starts from the zone's origin), Enter
 *   confirms. Every pick is spoken in the live region.
 *
 * Presentational: it reports the square picked and Enter; the sheet asks the server.
 */
@Component({
  selector: 'app-zone-move-map',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AreaNudge, AreaOverlay, AreaWindow, CombatMap, MatIconModule, NearOverlay, ZoneSwatch],
  template: `
    <p class="hint" [id]="id" [class.mr-visually-hidden]="!win.touch()">
      {{ win.touch() ? 'Toque para escolher o ponto' + (win.phone() && win.last() ? '; arraste para mover o mapa.' : '.') : '' }}
      <span class="mr-visually-hidden">As setas movem o quadrado.</span>
    </p>
    <app-area-window
      #win
      [columns]="columns()"
      [focus]="picked() ?? zone().origin ?? null"
      [view]="view()"
      [off]="!win.phone()"
    >
    <app-combat-map
      [cellPx]="win.cell()"
      [squarePicker]="{ hintId: id, sides: win.phone() }"
      (keydown)="keepKeyed($event, win)"
      [image]="image()"
      [mapName]="mapName()"
      [columns]="columns()"
      [rows]="rows()"
      [combatants]="combatants()"
      [isMaster]="master()"
      [layers]="layers()"
      [fog]="fog()"
      [view]="view()"
      [reach]="reach()"
      [chosen]="frame()"
      [pickSquares]="true"
      [showTurn]="false"
      (choose)="choose($event)"
      (confirm)="confirm.emit()"
    >
      <app-area-overlay
        class="zm__now"
        [columns]="columns()"
        [rows]="rows()"
        [squares]="zone().squares"
        [origin]="zone().origin ?? null"
        [corner]="win.phone() && taken(zone().origin)"
      />
      @if (sphere()) {
        @if (stop(); as stop) {
          <app-near-overlay
            [columns]="columns()"
            [rows]="rows()"
            [fill]="near().fill"
            [edge]="near().edge"
          />
          <app-area-overlay
            [columns]="columns()"
            [rows]="rows()"
            [squares]="[stop]"
            [origin]="stop"
            [corner]="win.phone() && taken(stop)"
          />
        }
      } @else if (preview(); as p) {
        <app-area-overlay
          [columns]="columns()"
          [rows]="rows()"
          [squares]="answer()?.squares ?? p.squares"
          [origin]="picked()"
          [corner]="win.phone() && taken(picked())"
        />
      }
    </app-combat-map>
    <ul legend class="mr-legend" aria-label="Legenda do mapa">
      <li><span class="zm__sw zm__sw--new" aria-hidden="true"></span>Nova posição</li>
      <li><span class="zm__sw zm__sw--now" aria-hidden="true"></span>Ponto atual</li>
      @if (sphere()) {
        <li class="zm__near"><app-zone-swatch [pattern]="0" [near]="true" />A até {{ nearText }}</li>
      }
    </ul>
    </app-area-window>
    <app-area-nudge
      [shown]="win.phone() && win.small() && !!picked()"
      [labelId]="id + '-nudge'"
      (step)="nudge($event, win)"
    />
    @if (refusal(); as text) {
      <div class="mr-notice mr-notice--danger" role="alert">
        <mat-icon aria-hidden="true">block</mat-icon>
        <p>{{ text }}</p>
      </div>
    }
    <p class="mr-visually-hidden" role="status" aria-live="polite">{{ spoken() }}</p>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-3);
      min-width: 0;
    }

    .hint {
      margin: 0;
      font-size: var(--mr-font-15);
      line-height: 20px;
    }

    .mr-legend {
      margin: 0;
    }

    .zm__near app-zone-swatch {
      margin-right: var(--mr-space-2);
      vertical-align: middle;
    }

    /* Under the frame of the picked square, which holds the distance's label. */
    app-area-overlay {
      --ao-layer: 1;
    }

    .zm__now {
      opacity: 0.5;
    }

    .zm__sw {
      display: inline-block;
      width: 14px;
      height: 14px;
      margin-right: var(--mr-space-2);
      border: 2px solid var(--mr-map-accent);
      vertical-align: middle;
    }

    .zm__sw--new {
      background: color-mix(in srgb, var(--mr-map-accent) 38%, transparent);
    }

    .zm__sw--now {
      border-style: dashed;
      opacity: 0.5;
    }
  `,
})
export class ZoneMoveMap {
  readonly image = input.required<CombatMapImage>();
  readonly mapName = input('');
  readonly columns = input.required<number>();
  readonly rows = input.required<number>();
  readonly combatants = input<readonly Combatant[]>([]);
  readonly layers = input<MapLayers | null>(null);
  readonly fog = input<Vision | null>(null);
  /** The zone being moved, as the combat has it now. */
  readonly zone = input.required<SpellZone>();
  /** The master reads the map: hidden creatures are drawn. */
  readonly master = input(false);
  /** The range of the move, in feet; 0 for none. */
  readonly rangeFt = input(0);
  /** A square past the range can be picked, and the server warns (the master acting for the caster). */
  readonly warnsBeyond = input(false);
  /** The square picked, as the sheet has it. */
  readonly picked = input<Square | null>(null);
  /** The zone is Flaming Sphere: where it stops, what is near and whom it hits come from `answer`, not from the browser. */
  readonly sphere = input(false);
  /** The server's answer for the picked square: the sphere's, and on a phone any area's. */
  readonly answer = input<PreviewSpellZoneMoveResponse | null>(null);

  /** A square was picked (a click, or an arrow key); the sheet decides if it can be confirmed. */
  readonly pick = output<Square>();
  /** Enter on the map. */
  readonly confirm = output<void>();

  protected readonly id = `zone-move-map-${nextId++}`;
  protected readonly spoken = signal('');
  /** The last square picked, before the sheet hands it back in `picked`. */
  private last: Square | null = null;
  /** A player on a map with fog: the window that stands for the map. */
  protected readonly view = computed(() =>
    fightWindow(this.fog(), this.combatants(), this.master()),
  );
  protected readonly nearText = metersText(NEAR_FT);
  /** Where the sphere would stand, as the server says. */
  protected readonly stop = computed<Square | null>(() => {
    const at = this.answer()?.origin;
    return at ? { col: at.col, row: at.row } : null;
  });
  protected readonly near = computed(() => {
    const stop = this.stop();
    return nearPaths(this.answer(), stop ? [stop] : [], NEAR_FT);
  });

  protected readonly preview = computed(() => {
    const at = this.picked();
    return at ? this.previewOf(at) : null;
  });
  /** The ring of the range around the zone's origin (zero radius draws nothing). */
  protected readonly reach = computed<Reach | null>(() => {
    const origin = this.zone().origin;
    return origin
      ? {
          origin: { col: origin.col, row: origin.row },
          leftDft: this.rangeFt() * DFT_PER_FOOT,
          squares: [],
        }
      : null;
  });
  protected readonly frame = computed<Chosen | null>(() => {
    const at = this.picked();
    const p = this.preview();
    if (!at || !p) {
      return null;
    }
    const label = this.answer()?.rammedId ? 'bate' : metersFixed(p.distanceFt);
    return { square: at, refused: p.refused, label };
  });
  protected readonly refusal = computed(() => {
    const p = this.preview();
    const subject = this.sphere() ? 'a esfera' : undefined;
    return p?.refused ? zoneRangeText(p, this.rangeFt(), subject) : '';
  });

  protected taken(at: Square | null | undefined): boolean {
    return holdsToken(at ?? null, this);
  }

  /** "Ajustar o ponto": a square over, inside the map or the window that stands for it. */
  protected nudge(by: Square, win: AreaWindow): void {
    const at = this.picked();
    if (at) {
      const frame = frameOf(this.view(), this.columns(), this.rows());
      const square = keptIn(frame, { col: at.col + by.col, row: at.row + by.row });
      this.choose(square);
      win.keep({ kind: 'point', square });
    }
  }

  protected keepKeyed(event: KeyboardEvent, win: AreaWindow): void {
    if (event.key.startsWith('Arrow') && this.last) {
      win.keep({ kind: 'point', square: this.last });
    }
  }

  protected choose(square: Square): void {
    this.last = square;
    this.spoken.set(zoneSquareSpoken(square, this.previewOf(square), this.view()));
    this.pick.emit(square);
  }

  private previewOf(at: Square) {
    const limit = { rangeFt: this.rangeFt(), warnsBeyond: this.warnsBeyond() };
    return zoneMovePreview(this.zone(), at, limit);
  }
}
