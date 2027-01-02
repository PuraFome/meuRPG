import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatantInitial } from '../../../../core/combat/combat-view';
import { moveLine } from '../../../../core/combat/move-line';
import { CombatantToken } from '../../../../shared/combatant-token/combatant-token';
import { EconomyShapes, economyShapes } from '../../../../shared/economy-shapes/economy-shapes';
import { WildBand } from '../../../../shared/wild-shape/wild-band';
import type { OwnHitPoints } from '../turn-panel/own-numbers';
import { combatantArmorClass } from '../../../../core/combat/combat-effects';
import { SURPRISED_WHY, SURPRISED_MARK } from '../../../../core/combat/surprise';
import { MasterHides } from '../contest-master/master-hides';

/**
 * The turn card of a player character on the master's "Turno" (C8-01, C8-02): "Vez do Pensantus", whose player plays on their own
 * screen, the numbers the master needs (hit points, armor class, movement), the turn's economy as shapes and "Agir por Pensantus", one
 * outlined button. The button is on every player turn: there is no "absent" mode to switch on first. A character at 0 hit points has no
 * button, its card is the death save (C8-03).
 */
@Component({
  selector: 'app-act-as-card',
  imports: [CombatantToken, EconomyShapes, MatButtonModule, MatIconModule, WildBand],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card" [attr.aria-label]="title()" data-testid="act-as-card">
      <div class="card__head">
        <app-combatant-token [initial]="initial()" [current]="true" [size]="48" />
        <div class="card__who">
          <h2 class="card__title">{{ title() }}</h2>
          <p class="card__sub">{{ sub() }}</p>
          @if (surprised()) {
            <span class="mr-tag mr-tag--pending"><mat-icon aria-hidden="true">bolt</mat-icon>{{ mark }}</span>
          }
        </div>
      </div>
      <dl class="tiles">
        <div class="tile">
          <dt>Pontos de vida</dt>
          <dd>
            @if (hitPoints(); as hp) {
              <b>{{ hp.current }}</b> de {{ hp.max }}
            } @else {
              <b>—</b>
            }
            @if (who().hitPointsTemporary; as temporary) {
              <span class="tile__temp">+{{ temporary }} temporários</span>
            }
          </dd>
        </div>
        <div class="tile">
          <dt>CA</dt>
          <dd>
            <b>{{ armorClass() ?? '—' }}</b>
          </dd>
        </div>
        <div class="tile">
          <dt>Deslocamento</dt>
          <dd>
            @if (surprised()) {
              <!-- The word does not fit the box: the dash is drawn, the tag and the reason below say why. -->
              <b><span aria-hidden="true">—</span><span class="mr-visually-hidden">Indisponível</span></b>
            } @else {
              <b>{{ line().left }}</b>
            }
          </dd>
        </div>
      </dl>
      @if (who().wildShapeBeastKey) {
        <!-- The form and the time it has left, which the master reads (584-04). -->
        <app-wild-band class="card__form" [beast]="who().wildShapeBeastNamePt" [detail]="time()" />
      }
      <app-economy-shapes [shapes]="shapes()" />
      <p class="card__wait">
        Esperando {{ who().label }}.
        @if (!surprised()) {
          Se o jogador não estiver, jogue este turno por ele.
        }
      </p>
      <button matButton="outlined" type="button" class="card__act" [disabled]="busy() || surprised()" [attr.aria-describedby]="surprised() ? 'act-why-' + who().id : null" (click)="act.emit()">
        <mat-icon aria-hidden="true">person</mat-icon>Agir por {{ who().label }}
      </button>
      @if (surprised()) {
        <p class="card__wait" [id]="'act-why-' + who().id">{{ actWhy }}</p>
      }
    </section>
  `,
  styleUrl: './act-as-card.scss',
})
export class ActAsCard {
  /** The character on turn. */
  readonly who = input.required<Combatant>();
  /** The title of the turn as the app words it everywhere ("Vez do Pensantus"). */
  readonly title = input.required<string>();
  /** "Mago 3": the class line the page knows. */
  readonly classLine = input('');
  /** The character's hit points from its vitals (the master reads the numbers). */
  readonly hitPoints = input<OwnHitPoints | null>(null);
  /** The time the character's form has left, as the server writes it ("52 min restantes"). */
  readonly time = input('');
  readonly busy = input(false);
  /** "Agir por …": the master takes the turn for the character. */
  readonly act = output<void>();

  protected readonly initial = computed(() => combatantInitial(this.who().label));
  protected readonly sub = computed(() =>
    [this.classLine(), 'o jogador joga na tela dele'].filter(Boolean).join(' · '),
  );
  protected readonly armorClass = computed(() => combatantArmorClass(this.who()));
  private readonly hides = inject(MasterHides);
  protected readonly surprised = computed(() => this.hides.isSurprised(this.who().id));
  protected readonly mark = SURPRISED_MARK;
  protected readonly actWhy = SURPRISED_WHY;
  protected readonly line = computed(() => moveLine(this.who(), false, this.surprised()));
  protected readonly shapes = computed(() =>
    economyShapes(this.who(), {
      surprised: this.surprised(),
      moveText: this.line().canMove ? this.line().left : null,
    }),
  );
}
