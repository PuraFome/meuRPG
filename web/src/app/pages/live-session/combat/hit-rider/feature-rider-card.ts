import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { NgTemplateOutlet } from '@angular/common';

import { HitRiderChoice, type HitRiderOffer } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  isEffect,
  isPull,
  riderButton,
  riderSentence,
  riderTitle,
  UNNAMED_PLAYER,
} from '../../../../core/combat/feature-rider-text';
import { isTableKey, riderOwnerKey } from '../../../../core/content/catalog';
import { metersText, SQUARE_FT } from '../../../../core/units';
import { CheckRow } from '../../../../shared/form-fields/check-row';
import { Segmented } from '../../../../shared/segmented/segmented';
import { TableMark } from '../../../../shared/table-mark/table-mark';
import type { FeaturePick } from './feature-rider-flow';

/**
 * The card of what one hit of a feature offers (#869, boards nc-01 and nc-02): one effect (a push, a pull or a lasting
 * effect) says its title, sentence, distance when it moves, and two buttons; several effects of the hit are check rows with one button. Nothing is sent until a button
 * is pressed.
 */
@Component({
  selector: 'app-feature-rider-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CheckRow, MatButtonModule, MatIconModule, NgTemplateOutlet, Segmented, TableMark],
  template: `
    @if (error()) {
      <div class="mr-notice mr-notice--danger" role="alert" data-testid="rider-error">
        <mat-icon aria-hidden="true">error</mat-icon>
        <p>{{ error() }}</p>
      </div>
    }
    <div
      class="mr-notice mr-notice--neutral rider"
      role="group"
      data-testid="hit-rider"
      [class.rider--one]="!several()"
      [attr.aria-label]="name()"
      [attr.aria-busy]="sending() ? 'true' : null"
    >
      <mat-icon aria-hidden="true">{{ icon() }}</mat-icon>
      <div class="rider__body">
        @if (several()) {
          <p class="rider__text">
            <strong>{{ lead() }}Acerto em {{ target() }}</strong> · {{ offers().length }} efeitos{{ suffix() ? ' · ' + suffix() : '' }}
          </p>
          @for (o of offers(); track o.id) {
            <div class="rider__fx">
              <app-check-row
                [label]="o.actionNamePt"
                [sub]="sentence(o)"
                [checked]="!unchecked().has(o.id)"
                [disabled]="busy()"
                (toggled)="toggle(o.id, $event)"
              >
                <app-table-mark appRowTag [fromTable]="table(o)" />
              </app-check-row>
              @if (chooses(o)) {
                <app-segmented
                  [label]="distanceLabel(o)"
                  [segments]="segments(o)"
                  [value]="'' + feet(o)"
                  (choose)="choose(o.id, $event)"
                />
              }
            </div>
          }
          @if (decider()) {
            <ng-container *ngTemplateOutlet="who" />
          }
        } @else {
          @for (o of offers(); track o.id) {
            <div class="rider__said">
              <p class="rider__text">
                <strong>{{ title(o) }}</strong>
                @if (table(o)) {
                  &ngsp;<app-table-mark [fromTable]="true" />
                }
                em {{ target() }}{{ suffix() ? ' · ' + suffix() : '' }}
              </p>
              <p class="rider__hint" [id]="'rider-' + o.id">
                {{ sentence(o) }}
                @if (!noMap() && !o.saveAbility && pushes(o)) {
                  <span class="rider__wide">Para antes de uma parede ou de uma criatura.</span>
                }
              </p>
              @if (decider()) {
                <ng-container *ngTemplateOutlet="who" />
              }
            </div>
            @if (chooses(o)) {
              <app-segmented
                [label]="distanceLabel(o)"
                [segments]="segments(o)"
                [value]="'' + feet(o)"
                (choose)="choose(o.id, $event)"
              />
            }
          }
        }
        <div class="rider__btns">
          <button
            matButton="outlined"
            type="button"
            data-answer
            [class.mr-button--off]="picked().length === 0"
            [disabled]="busy() || picked().length === 0"
            [disabledInteractive]="picked().length === 0"
            [attr.aria-describedby]="describedBy()"
            (click)="apply()"
          >
            {{ applyLabel() }}
          </button>
          <button
            matButton
            type="button"
            [disabled]="busy()"
            [attr.aria-label]="'Dispensar ' + names()"
            (click)="decline()"
          >
            Dispensar
          </button>
        </div>
        @if (picked().length === 0) {
          <p class="rider__hint" [id]="whyId()">Marque um efeito ou dispense.</p>
        }
      </div>
    </div>
    <ng-template #who>
      <p class="rider__hint rider__who">
        <mat-icon aria-hidden="true">person</mat-icon>
        <span>{{ decider() }} decide. Você pode responder {{ forWhom() }}.</span>
      </p>
    </ng-template>
  `,
  styles: `
    :host {
      display: contents;
    }

    .rider {
      align-items: flex-start;
      // Brought into view (`focusRider`), it stands clear of the page's top bar.
      scroll-margin-top: calc(var(--mr-app-bar-height) + var(--mr-space-2));
    }

    .rider__body,
    .rider__said,
    .rider__fx {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-1);
      min-width: 0;
    }

    .rider__body {
      flex: 1;
      gap: var(--mr-space-3);
    }

    .rider__text,
    .rider__hint {
      margin: 0;
    }

    .rider__hint {
      color: var(--mr-ink-muted);
      font-size: var(--mr-font-14);
    }

    .rider__who {
      display: flex;
      align-items: center;
      gap: var(--mr-space-2);

      mat-icon {
        flex: none;
        width: 16px;
        height: 16px;
        font-size: 16px;
      }
    }

    .rider__wide {
      display: none;
    }

    .rider__btns {
      display: flex;
      flex-wrap: wrap;
      gap: var(--mr-space-2);
    }

    // From the laptop up, one effect is one row: the words, the distances, the buttons.
    @media (min-width: 1024px) {
      .rider__wide {
        display: inline;
      }

      // It wraps where the column is narrow, as the master's "Turno" is.
      .rider--one .rider__body {
        flex-direction: row;
        flex-wrap: wrap;
        align-items: center;
      }

      .rider--one .rider__said {
        flex: 1 1 15rem;
      }
    }
  `,
})
export class FeatureRiderCard {
  /** The open offers of one hit, at least one. */
  readonly offers = input.required<readonly HitRiderOffer[]>();
  readonly target = input.required<string>();
  /** "1º acerto" when the same effect and target are open twice, else `''`. */
  readonly suffix = input('');
  /** The player who decides, when the master looks at their offer (`decidedBy`); `''` on the card of whoever answers. */
  readonly decider = input('');
  /** The name the move goes away from or toward on that card: the attacker's. */
  readonly from = input('');
  /** The table creature that made the hit: its name is the title, and the move goes away from or toward it. */
  readonly creature = input('');
  /** A combat without a map: no distance. */
  readonly noMap = input(false);
  readonly busy = input(false);
  readonly sending = input(false);
  readonly error = input('');
  readonly answer = output<readonly FeaturePick[]>();

  /** Kept by offer id, so a read of the combat keeps what was chosen. */
  private readonly distances = signal<ReadonlyMap<string, number>>(new Map());
  protected readonly unchecked = signal<ReadonlySet<string>>(new Set());

  protected readonly several = computed(() => this.offers().length > 1);
  protected readonly picked = computed(() =>
    this.offers().filter((o) => !this.several() || !this.unchecked().has(o.id)),
  );
  /** Each name once: a push and an effect of one feature share it. */
  protected readonly names = computed(() =>
    [...new Set(this.offers().map((o) => o.actionNamePt))].join(' e '),
  );
  /** "Brisa: " before the title of the master's card. */
  protected readonly lead = computed(() => (this.decider() ? `${this.decider()}: ` : ''));
  protected readonly name = computed(() => {
    if (this.several()) {
      return `${this.lead()}Acerto em ${this.target()}: ${this.offers().length} efeitos`;
    }
    const suffix = this.suffix() ? `, ${this.suffix()}` : '';
    return `${this.title(this.offers()[0])} em ${this.target()}${suffix}`;
  });
  protected readonly icon = computed(() => {
    if (this.several()) {
      return 'gps_fixed';
    }
    const only = this.offers()[0];
    if (isEffect(only)) {
      return 'hourglass_empty';
    }
    return isPull(only) ? 'arrow_back' : 'arrow_forward';
  });
  protected readonly forWhom = computed(() =>
    this.decider() === UNNAMED_PLAYER ? 'pelo jogador' : `por ${this.decider()}`,
  );
  protected readonly applyLabel = computed(() => {
    const picked = this.picked();
    if (picked.length === 0) {
      return 'Aplicar';
    }
    if (picked.length > 1) {
      return `Aplicar ${picked.length === 2 ? 'os dois' : `os ${picked.length}`}`;
    }
    const [only] = picked;
    const said = riderButton(only, this.feet(only), this.noMap());
    // What is left of several effects names the lasting one; a move says its distance.
    return this.several() && isEffect(only) ? `${said} ${only.actionNamePt}` : said;
  });

  protected pushes(o: HitRiderOffer): boolean {
    return !isPull(o) && !isEffect(o);
  }

  protected table(o: HitRiderOffer): boolean {
    return !this.creature() && isTableKey(riderOwnerKey(o.actionKey));
  }

  protected sentence(o: HitRiderOffer): string {
    return riderSentence(o, this.noMap(), this.from(), this.creature());
  }

  /** A creature's title is the same for whoever reads it: it never takes the player's name. */
  protected title(o: HitRiderOffer): string {
    const said = riderTitle(o, this.creature());
    return this.creature() ? said : `${this.lead()}${said}`;
  }

  protected chooses(o: HitRiderOffer): boolean {
    return !this.noMap() && o.maxFt > SQUARE_FT;
  }

  protected feet(o: HitRiderOffer): number {
    return this.distances().get(o.id) ?? o.maxFt;
  }

  protected distanceLabel(o: HitRiderOffer): string {
    return `Distância do ${isPull(o) ? 'puxão' : 'empurrão'}`;
  }

  protected segments(o: HitRiderOffer) {
    return Array.from({ length: Math.floor(o.maxFt / SQUARE_FT) }, (_, i) => {
      const feet = (i + 1) * SQUARE_FT;
      return { value: `${feet}`, label: metersText(feet), disabled: this.busy() };
    });
  }

  protected choose(id: string, feet: string): void {
    this.distances.update((m) => new Map(m).set(id, Number(feet)));
  }

  protected toggle(id: string, checked: boolean): void {
    this.unchecked.update((all) => {
      const next = new Set(all);
      if (checked) {
        next.delete(id);
      } else {
        next.add(id);
      }
      return next;
    });
  }

  protected whyId(): string {
    return `rider-${this.offers()[0].id}-why`;
  }

  protected describedBy(): string | null {
    if (this.picked().length === 0) {
      return this.whyId();
    }
    return this.several() ? null : `rider-${this.offers()[0].id}`;
  }

  protected apply(): void {
    if (this.busy()) {
      return;
    }
    this.answer.emit(
      this.picked().map((offer) => ({
        offer,
        choice: offer.choice,
        distanceFt: this.chooses(offer) ? this.feet(offer) : undefined,
      })),
    );
  }

  protected decline(): void {
    this.answer.emit(this.offers().map((offer) => ({ offer, choice: HitRiderChoice.DECLINE })));
  }
}
