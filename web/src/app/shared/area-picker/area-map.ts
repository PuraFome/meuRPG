import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  afterRenderEffect,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { MatIconModule } from '@angular/material/icon';

import {
  AreaPlacement,
  type Combatant,
  type PreviewSpellAreaResponse,
  type TargetInReach,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { type AreaPick, samePick } from '../../core/combat/area-flow';
import { announcement, centerLabel, mapLabelOf, outOfRangeText } from '../../core/combat/area-text';
import type { Square } from '../../core/combat/combat-grid';
import { type Body, bodyOf, nearestHeld } from '../../core/combat/space';
import { BURNING_PATTERN, zonePattern } from '../../core/combat/zone-pattern';
import {
  type AreaShape,
  type Direction,
  directionWord,
  cellsPath,
  outlinePath,
  rangeFromSpace,
} from '../../core/combat/spell-area';
import type { MapLayers } from '../../core/maps/layers';
import type { Vision } from '../../core/maps/vision';
import { type WallChoice, wallZoneView } from '../../core/combat/spell-wall';
import { metersText } from '../../core/units';
import { CombatMap, type Chosen, type CombatMapImage } from '../combat-map/combat-map';
import { ZoneLayer } from '../combat-map/zone-layer/zone-layer';
import { ZoneSwatch } from '../combat-map/zone-layer/zone-swatch';
import { CombatantToken } from '../combatant-token/combatant-token';
import { MapLayersLegend } from '../map-layers/map-layers-legend';
import { AreaAnnouncer } from './area-announcer';
import { mapHint } from './area-hint';
import { nearPaths } from './area-near';
import { AreaNudge } from './area-nudge';
import { AreaWindow } from './area-window';
import {
  areaLine,
  beyondPath,
  pickOf,
  clampSquare,
  holdsToken,
  leavesFrom,
  originOf,
  templateOf,
  edgeMarkOf,
  squareUnder,
  arrowPick,
  beyondReach,
} from './area-moves';
import { AreaPointer } from './area-pointer';
import { CenterList } from './center-list';
import { type CenterOption, centerOptions } from './center-options';
import { WallDrag } from './wall-drag';

let nextId = 0;

/**
 * Step 1 of an area spell on the map (PM-02a states 2 and 2b, PM-02b states 5 to 7, PM-02d state 11): the battle map with
 * the spell's template over it.
 *
 * - **Placing:** the template follows the mouse, and a click places the point. A still finger chooses the square under it; one
 *   that moves pans the window (`app-area-window`) and chooses nothing. Once placed, the template fills, the diamond marks the
 *   origin and a dashed line measures it from the caster. A second tap on the same point confirms. On a phone a point on a
 *   square with a creature is framed, with the diamond in its corner. A cone, a line and a cube of range Self take the nearest
 *   of eight directions from the caster instead.
 * - **The server's word:** once a preview answers for the placed point (`preview`), its squares replace the outline and its
 *   point is the effective one; when a wall moved it, the tap is drawn as an ✕ and the origin where the server put it.
 * - **Range:** the squares beyond a point spell's range are dimmed. A player's tap there places nothing and says why; the
 *   master is not held to it, and the dimming is only a hint for him.
 * - **Keyboard:** the map is a focusable `role="application"`. Arrows move the point a square (Shift: five) or turn the
 *   direction 45°; Enter places, and on a placed point confirms; Escape cancels; C opens "Centrar em…" ("Apontar para…"), the
 *   listbox of the creatures the caster sees, the caster and "Um quadrado do mapa (use as setas)". Each move is announced
 *   politely after a 300 ms pause; a count of creatures only after a preview, never a name.
 *
 * Presentational: it reports places and confirmations; the page asks the server.
 */
@Component({
  selector: 'app-area-map',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    AreaNudge,
    AreaWindow,
    CombatMap,
    CombatantToken,
    MapLayersLegend,
    MatIconModule,
    NgTemplateOutlet,
    ZoneLayer,
    ZoneSwatch,
  ],
  templateUrl: './area-map.html',
  styleUrl: './area-map.scss',
})
export class AreaMap {
  private readonly injector = inject(Injector);

  readonly image = input.required<CombatMapImage>();
  readonly mapName = input('');
  readonly columns = input.required<number>();
  readonly rows = input.required<number>();
  readonly combatants = input<readonly Combatant[]>([]);
  readonly layers = input<MapLayers | null>(null);
  readonly fog = input<Vision | null>(null);
  /** The master: hidden creatures are drawn, and the range does not hold him. */
  readonly master = input(false);
  readonly casterId = input.required<string>();
  /** The spell's Portuguese name ("Bola de Fogo"). */
  readonly spell = input.required<string>();
  readonly placement = input.required<AreaPlacement>();
  readonly area = input.required<AreaShape>();
  /** How far a point may be from the caster, in feet; 0 for a shape that comes out of the caster. */
  readonly rangeFt = input(0);
  readonly placed = input<AreaPick | null>(null);
  readonly preview = input<PreviewSpellAreaResponse | null>(null);
  /** How far from the area a creature is near it (Flaming Sphere, 5); 0 for any other area. The squares near the placed one
   * are drawn as the server answered them. */
  readonly nearFt = input(0);
  /** The square refused because a creature holds it: framed as refused until another is picked. */
  readonly refused = input<Square | null>(null);
  /** Step 2: the map only shows the area, and takes no tap. */
  readonly readOnly = input(false);
  /** The creatures the caster sees, with their distances (`SpellTargets.targets`): the list of "Centrar em…". */
  readonly seen = input<readonly TargetInReach[]>([]);
  /** A spell that lays a wall (Wall of Fire): the point is the start of a line or the center of a ring, and the server's wall and
   * burning side are drawn instead of the area's outline. A drag on a line also says its direction (`aimed`). */
  readonly wall = input<WallChoice | null>(null);
  /** The focus goes to the map when the step opens. */
  readonly autofocus = input(false);

  /** A point or a direction placed; `null` when a tap outside the range took the old one away. */
  readonly place = output<AreaPick | null>();
  /** A drag that lays a line: its first square and the way (one of eight) it runs. */
  readonly aimed = output<{ square: Square; direction: Direction }>();
  /** A second tap on the same place, or Enter on it. */
  readonly confirm = output<void>();
  /** Escape on the map: back to the step before. */
  readonly dismiss = output<void>();

  protected readonly id = `area-map-${nextId++}`;
  private readonly app = viewChild<ElementRef<HTMLElement>>('app');
  private readonly listbox = viewChild<ElementRef<HTMLElement>>('listbox');
  private readonly centerButton = viewChild<ElementRef<HTMLButtonElement>>('center');

  /** The template under the pointer, the finger or the arrow keys, not placed yet. */
  protected readonly hover = signal<AreaPick | null>(null);
  private readonly window = viewChild(AreaWindow);
  /** The hover came from the keyboard, so the hint follows it (a mouse that only passes over does not rewrite it). */
  private readonly hoverByKey = signal(false);
  protected readonly pointer = new AreaPointer({
    readOnly: () => this.readOnly(),
    pickUnder: (event) => this.pickAt(squareUnder(event, this.columns(), this.rows())),
    hover: this.hover,
    setHover: (pick, byKey) => this.setHover(pick, byKey),
    tap: (pick) => this.tap(pick),
  });
  private readonly wallDrag = new WallDrag({
    readOnly: () => this.readOnly(),
    squareAt: (event) => squareUnder(event, this.columns(), this.rows()),
    hover: (pick) => this.setHover(pick, false),
    tap: (pick) => this.tap(pick),
    aimed: (square, direction) => this.aim(square, direction),
  });
  /** A straight wall is laid by a drag of the mouse; a finger's drag pans, so a tap sets its start. */
  protected gesture(e: PointerEvent): WallDrag | AreaPointer {
    return this.wall()?.ring === false && e.pointerType === 'mouse' ? this.wallDrag : this.pointer;
  }
  private readonly phone = computed(() => !!this.window()?.phone());
  /** "Fora do alcance." and why, after a tap outside the range. */
  protected readonly refusal = signal('');
  /** The refusal is drawn over the map, and on a phone, where nothing above the map may move, under it. */
  protected readonly over = computed(() => (this.phone() ? '' : this.refusal()));
  protected readonly under = computed(() => (this.phone() ? this.refusal() : ''));
  protected readonly list = new CenterList({
    readOnly: () => this.readOnly(),
    options: () => this.options(),
    choose: (option) => {
      if (option.square) {
        this.tap(this.pickAt(option.square));
        this.window()?.show(option.square);
      }
    },
    focusOf: (where) =>
      (where === 'list' ? this.listbox() : where === 'button' ? this.centerButton() : this.app())
        ?.nativeElement,
    injector: this.injector,
  });
  private readonly announcer = new AreaAnnouncer();
  /** What the live region says, a pause after the last move. */
  protected readonly spoken = this.announcer.spoken;

  protected readonly Placement = AreaPlacement;
  protected readonly isPoint = computed(() => this.placement() === AreaPlacement.POINT);
  protected readonly isDirection = computed(() => this.placement() === AreaPlacement.DIRECTION);

  /** What stands on the map for the caster: every distance is from the nearest square it holds, as the server's. */
  protected readonly body = computed<Body | null>(() => bodyOf(this.combatants(), this.casterId()));

  /** What the template shows: the hover, or what is placed. */
  protected readonly shown = computed(
    () => (this.readOnly() ? null : this.hover()) ?? this.placed(),
  );
  /** The template is the placed one (filled), not one that moves (dashed). */
  protected readonly filled = computed(() => {
    const placed = this.placed();
    return !!placed && samePick(this.shown(), placed);
  });

  /** The squares drawn: the server's, for the placed point it answered for; otherwise the browser's outline. */
  protected readonly squares = computed<readonly Square[]>(() => {
    const p = this.preview();
    if (this.wall()) {
      return [];
    }
    return p && this.filled()
      ? p.squares.map((q) => ({ col: q.col, row: q.row }))
      : templateOf(
          this.shown(),
          this.leaves(),
          this.area(),
          this.columns(),
          this.rows(),
          this.nearFt() > 0,
        );
  });
  /** The squares near the placed sphere, as the server answered them. */
  protected readonly near = computed(() =>
    nearPaths(this.filled() ? this.preview() : null, this.squares(), this.nearFt()),
  );
  protected readonly refusedFrame = computed<Chosen | null>(() => {
    const square = this.refused();
    return square && !this.placed() ? { square, refused: true } : null;
  });
  private readonly leaves = computed(() =>
    leavesFrom(this.shown(), this.body(), this.layers(), this.filled() ? this.preview() : null),
  );
  /** The wall the server laid for the placed start, as the zone the map draws (bricks and the burning side's arrows). */
  protected readonly wallZones = computed(() => {
    const wall = this.wall();
    // The last answer stays drawn while the next one is on its way, so a change does not flicker.
    const p = this.preview() ?? this.lastWall();
    return wall && p && this.placed() ? [wallZoneView(p, wall.side)] : [];
  });
  private readonly lastWall = signal<PreviewSpellAreaResponse | null>(null);
  protected readonly wallPattern = zonePattern('spell:wall-of-fire');
  protected readonly burningPattern = BURNING_PATTERN;
  protected readonly fillPath = computed(() => cellsPath(this.squares()));
  protected readonly edgePath = computed(() => outlinePath(this.squares()));

  /** The effective point of origin: the server's when it answered, else the point placed (or hovered). */
  protected readonly origin = computed<Square | null>(() => {
    // A wall's start stays on the placed square: a hover does not move it.
    const pick = this.wall() ? (this.placed() ?? this.shown()) : this.shown();
    const answered = this.wall() ? samePick(pick, this.placed()) : this.filled();
    return originOf(pick, answered ? this.preview() : null);
  });
  /** The point tapped when a wall moved it: drawn as an ✕ beside the real origin. */
  protected readonly tapped = computed<Square | null>(() => {
    const pick = this.placed();
    return this.filled() && this.preview()?.moved && pick?.kind === 'point' ? pick.square : null;
  });
  /** The diamond of a shape out of the caster: on the caster's side the area leaves from. */
  protected readonly edgeMark = computed(() =>
    edgeMarkOf(this.shown(), this.leaves(), this.columns(), this.rows()),
  );
  /** On a phone, the point's square holds a creature drawn here. */
  protected readonly occupied = computed(() => this.phone() && holdsToken(this.origin(), this));
  /** The dashed line from the caster to the point, with its length ("7,5 m"). */
  protected readonly line = computed(() => {
    const to = this.origin();
    const from = to && this.nearest(to);
    return areaLine(from, to, this.columns(), this.rows(), this.phone());
  });
  /** A player on a map with fog is not told where it ends: the steps of a point are not held at the edge. */
  private readonly edge = computed(() => (!this.master() && this.fog() ? -1 : this.columns()));
  /** The squares beyond the range, dimmed (a point spell with a range). */
  protected readonly dimPath = computed(() =>
    this.isPoint()
      ? beyondPath(this.body()?.held ?? [], this.rangeFt(), this.columns(), this.rows())
      : '',
  );
  protected readonly rangeText = computed(() => metersText(this.rangeFt()));
  protected readonly hasHidden = computed(
    () => this.master() && this.combatants().some((c) => c.placed && c.hidden),
  );

  protected readonly hint = computed(() => {
    const pick = (this.hoverByKey() ? this.hover() : null) ?? this.placed();
    return mapHint(pick, {
      placement: this.placement(),
      area: this.area(),
      wall: this.wall(),
      nearFt: this.nearFt(),
      rangeFt: this.rangeFt(),
      distanceFt: pick ? this.distanceOf(pick) : 0,
      touch: !!this.window()?.touch(),
    });
  });
  protected readonly mapLabel = computed(() =>
    mapLabelOf(this.spell(), this.placement(), this.wall()),
  );
  protected readonly centerText = computed(() => centerLabel(this.placement()));

  /** "Centrar em…": the creatures the caster sees, nearest list order as the server gave it, then the caster and the arrows. */
  protected readonly options = computed<readonly CenterOption[]>(() =>
    centerOptions(this.combatants(), this.seen(), this.casterId(), this.isPoint()),
  );

  constructor() {
    // Also when the map is picked on again after it was shown to read only (the master's dialog keeps it for both steps).
    afterRenderEffect(() => {
      if (this.autofocus() && !this.readOnly()) {
        this.app()?.nativeElement.focus({ preventScroll: true });
      }
    });
    inject(DestroyRef).onDestroy(() => this.announcer.clear());
    // The count of creatures is said once the server answered for the place on the map.
    effect(() => {
      const p = this.preview();
      if (p && this.wall()) {
        this.lastWall.set(p);
      }
      if (p && untracked(() => this.filled() && !this.phone())) {
        untracked(() => this.say(this.placed()));
      }
    });
  }

  // ---- what each place means ----

  private distanceOf(pick: AreaPick): number {
    const body = this.body();
    return pick.kind === 'point' && body ? rangeFromSpace(body.held, pick.square) : 0;
  }

  /** The square the caster holds nearest to another. */
  private nearest(to: Square): Square | null {
    return this.body() && nearestHeld(this.body()!.held, to);
  }

  /** The refused square as a pick: where the arrows and the step buttons start from. */
  private pickAtRefused(): AreaPick | null {
    return this.refused() && this.pickAt(this.refused()!);
  }

  /** The pick a square makes on this map. */
  private pickAt(square: Square): AreaPick | null {
    return pickOf(square, this.isPoint(), this.nearest(square));
  }

  /** A tap (or Enter, or a pick in the list) on a place: places it, confirms it when it is the placed one, or refuses it. */
  private tap(pick: AreaPick | null): void {
    if (!pick || this.readOnly()) {
      return;
    }
    if (this.outOfRange(pick)) {
      this.place.emit(null);
      return;
    }
    this.refusal.set('');
    this.hover.set(null);
    if (samePick(pick, this.placed())) {
      this.confirm.emit();
      return;
    }
    this.place.emit(pick);
    this.say(pick);
  }

  /** A point beyond the range of a player's spell: says why and drops the old point. The master is not held to it. */
  private outOfRange(pick: AreaPick): boolean {
    const body = this.body();
    if (!body || this.master() || !beyondReach(pick, body.held, this.rangeFt())) {
      return false;
    }
    const text = outOfRangeText(this.spell(), this.rangeFt(), this.distanceOf(pick));
    this.refusal.set(text);
    this.hover.set(null);
    this.announcer.now(`Fora do alcance. ${text}`);
    return true;
  }

  /** The end of a drag on a line: the start and the way, unless the start is out of reach. */
  private aim(square: Square, direction: Direction): void {
    const pick: AreaPick = { kind: 'point', square };
    if (this.outOfRange(pick)) {
      this.place.emit(null);
      return;
    }
    this.refusal.set('');
    this.hover.set(null);
    this.aimed.emit({ square, direction });
    this.announcer.say(
      `${announcement(this.placement(), this.distanceOf(pick), null, null)}, direção ${directionWord(direction)}`,
    );
  }

  // ---- pointer ----

  protected onPointerCancel(): void {
    this.pointer.cancel();
    this.wallDrag.cancel();
  }

  // ---- keyboard ----

  protected onKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.hover.set(null);
      this.dismiss.emit();
      return;
    }
    if (this.readOnly()) {
      return;
    }
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      this.tap(this.hover() ?? this.placed());
      return;
    }
    if (event.key === 'c' || event.key === 'C') {
      event.preventDefault();
      this.list.show();
      return;
    }
    const next = arrowPick(
      event,
      this.hover() ?? this.placed() ?? this.pickAtRefused(),
      this.body()?.held[0] ?? null,
      this.isPoint(),
      this.edge(),
      this.rows(),
    );
    if (next) {
      event.preventDefault();
      this.setHover(next, true);
      this.say(next);
      this.window()?.keep(next);
    }
  }

  private setHover(pick: AreaPick | null, byKey: boolean): void {
    this.hoverByKey.set(byKey);
    this.hover.set(pick);
  }

  /** "Ajustar o ponto, um quadrado por toque": moves the placed point one square, as a tap there. */
  protected nudge(dc: number, dr: number): void {
    const pick = this.placed() ?? this.pickAtRefused();
    if (pick?.kind !== 'point') {
      return;
    }
    const square = clampSquare(
      { col: pick.square.col + dc, row: pick.square.row + dr },
      this.edge(),
      this.rows(),
    );
    this.tap({ kind: 'point', square });
    this.window()?.keep({ kind: 'point', square });
  }

  // ---- the live region ----

  private say(pick: AreaPick | null): void {
    if (!pick) {
      return;
    }
    // On a phone the count is said by the line over the buttons alone.
    const p = this.phone() ? null : this.preview();
    const seen = p && samePick(pick, this.placed()) ? p.targets.length : null;
    this.announcer.say(
      announcement(
        this.placement(),
        this.distanceOf(pick),
        pick.kind === 'direction' ? pick.direction : null,
        seen,
        this.nearFt() > 0,
      ),
    );
  }

  // ---- drawing ----

  protected pct(n: number, of: number): number {
    return (n / of) * 100;
  }
}
