import {
  afterRenderEffect,
  ElementRef,
  ChangeDetectionStrategy,
  Component,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { DOCUMENT } from '@angular/common';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import {
  HitRiderChoice,
  HitRiderKind,
  type Combatant,
  type HitRiderOffer,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { Ability } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { abilityName } from '../../../../core/content/feat-text';
import { CreaturesClient } from '../../../../core/creatures/creatures-client';
import { CREATURE_SIZES } from '../../../../core/creatures/creature-types';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import { textSource } from '../../../../core/creatures/creature-format';
import { AttackText } from '../../../../shared/attack-text/attack-text';
import { dcLabel } from '../../../../core/format/save-dc';
import { riderOwnerKey } from '../../../../core/content/catalog';
import { RiderFocus } from './rider-focus';
import { decidedBy } from '../../../../core/combat/feature-rider-text';
import { FeatureRiderCard } from './feature-rider-card';
import type { FeatureRiderFlow } from './feature-rider-flow';

/** What the monk picks on an offer. */
export interface RiderPick {
  readonly id: string;
  readonly choice: HitRiderChoice;
}

/** A card to draw: one offer, or the feature offers of one hit (`hit`). */
interface DrawnCard {
  readonly key: string;
  readonly offer: HitRiderOffer;
  readonly hit: {
    readonly offers: readonly HitRiderOffer[];
    readonly suffix: string;
    readonly decider: string;
    readonly from: string;
  } | null;
}

/**
 * The riders after a hit. The monk's (SRD 5.1, Monk): the Open Hand technique on a Flurry of
 * Blows hit, and Stunning Strike (1 ki point) on a melee hit. Each offer is optional and
 * answered once. The target's save is rolled by the app; the DC is the ki save DC.
 * A creature's rider (kind CREATURE, the master's alone) is the attack's save or grapple from the stat block: "Pedir
 * teste de resistência de Brisa (CD 10, Constituição)" or "Agarrar (CD de fuga 12)", with "Aplicar" and "Dispensar". Under it, the SRD's text of the action as a reminder ("Texto do SRD": the creature-type
 * and size exceptions the plan does not hold are the master's call) and, when the stat block sets one, the size limit. A
 * reminder (#1637, kind REMINDER) is what the text says after the hit and the app does not do: dashed, with the text and
 * one button that closes it, the master's alone (`master`); its sentence is said by a live region that is always on the page.
 */
@Component({
  selector: 'app-hit-rider-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AttackText, FeatureRiderCard, MatButtonModule, MatIconModule],
  host: { '(focusin)': 'focus.entered($event)', '(focusout)': 'focus.left($event)' },
  template: `
    <div class="mr-visually-hidden" role="status" data-testid="reminder-said">
      @for (s of said(); track s.id) {
        <span>{{ s.line }}</span>
      }
    </div>
    <div class="mr-live rider__live" role="status">
      @if (feature()?.note(); as note) {
        <p class="rider__note" data-testid="rider-note" tabindex="-1">
          <mat-icon aria-hidden="true">check_circle</mat-icon>{{ note }}
        </p>
      }
    </div>
    @if (error()) {
      <div class="mr-notice mr-notice--danger" role="alert" data-testid="rider-error">
        <mat-icon aria-hidden="true">error</mat-icon>
        <p>{{ error() }}</p>
      </div>
    }
    @for (card of cards(); track card.key) {
      @let o = card.offer;
      @if (card.hit; as hit) {
        <app-feature-rider-card
          [offers]="hit.offers"
          [target]="label(o.targetId)"
          [suffix]="hit.suffix"
          [decider]="hit.decider"
          [from]="hit.from"
          [noMap]="noMap()"
          [busy]="busy()"
          [sending]="feature()?.sending() === card.key"
          [error]="feature()?.errors()?.get(card.key) ?? ''"
          (answer)="feature()?.answer(card.key, $event)"
        />
      } @else if (isReminder(o)) {
        <div class="mr-notice rider rider--reminder" role="group" [attr.aria-label]="creatureTitle(o) + ' em ' + label(o.targetId)" data-testid="hit-reminder">
          <mat-icon aria-hidden="true">description</mat-icon>
          <div class="rider__body">
            <p class="rider__text">
              <strong>{{ creatureTitle(o) }}</strong>
              em {{ label(o.targetId) }}
            </p>
            <p class="rider__hint" [id]="hintId(o, 'reminder')">{{ reminderLine(o) }}</p>
            @if (o.text) {
              <app-attack-text [fold]="false" [text]="o.text" [actionKey]="o.actionKey" />
            }
            <div class="rider__btns rider__btns--row">
              <button
                matButton="outlined"
                type="button"
                data-answer
                [disabled]="busy()"
                disabledInteractive
                [attr.aria-label]="closeName(o)"
                [attr.aria-describedby]="hintId(o, 'reminder')"
                (click)="pick(o, choices.DECLINE)"
              >
                Fechar o lembrete
              </button>
            </div>
          </div>
        </div>
      } @else if (isCreature(o)) {
        <div class="mr-notice mr-notice--neutral rider" role="group" [attr.aria-label]="creatureTitle(o)" data-testid="hit-rider">
          <mat-icon aria-hidden="true">pets</mat-icon>
          <div class="rider__body">
            <p class="rider__text">
              <strong>{{ creatureTitle(o) }}</strong>
              em {{ label(o.targetId) }}
            </p>
            <p class="rider__hint" [id]="hintId(o, 'creature')">{{ creatureLine(o) }}</p>
            @if (sizeLimit(o); as limit) {
              <p class="rider__hint" data-testid="rider-size">{{ limit }}</p>
            }
            @if (o.text) {
              <app-attack-text [text]="o.text" [actionKey]="o.actionKey" [name]="creatureTitle(o)" />
            } @else if (srdText(o); as text) {
              <div class="rider__srd" data-testid="rider-srd">
                <strong>{{ isTableText(o) ? 'Texto da ficha' : 'Texto do SRD' }}</strong>
                <p class="rider__hint" [attr.lang]="isTableText(o) ? null : 'en'">{{ text }}</p>
              </div>
            }
            <div class="rider__btns rider__btns--row">
              <button
                matButton="outlined"
                type="button"
                data-answer
                [disabled]="busy()"
                [attr.aria-label]="'Aplicar ' + creatureTitle(o)"
                [attr.aria-describedby]="hintId(o, 'creature')"
                (click)="pick(o, choices.APPLY)"
              >
                Aplicar
              </button>
              <button matButton type="button" [disabled]="busy()" [attr.aria-label]="'Dispensar ' + creatureTitle(o)" (click)="pick(o, choices.DECLINE)">Dispensar</button>
            </div>
          </div>
        </div>
      } @else {
      <div class="mr-notice mr-notice--neutral rider" role="group" [attr.aria-label]="title(o)" data-testid="hit-rider">
        <mat-icon aria-hidden="true">sports_martial_arts</mat-icon>
        <div class="rider__body">
          <p class="rider__text">
            <strong>{{ title(o) }}</strong>
            em {{ label(o.targetId) }}
          </p>
          <div class="rider__btns">
            @if (isOpenHand(o)) {
              <div class="rider__opt">
                <button
                  matButton="outlined"
                  type="button"
                  data-answer
                  [disabled]="busy()"
                  [attr.aria-describedby]="hintId(o, 'prone')"
                  (click)="pick(o, choices.PRONE)"
                >
                  Técnica da Mão Aberta: Derrubar (teste de Destreza)
                </button>
                <p class="rider__hint" [id]="hintId(o, 'prone')">{{ proneHint(o) }}</p>
              </div>
              <div class="rider__opt">
                <button
                  matButton="outlined"
                  type="button"
                  data-answer
                  [disabled]="busy()"
                  [attr.aria-describedby]="hintId(o, 'push')"
                  (click)="pick(o, choices.PUSH)"
                >
                  Empurrar até 4,5 m (teste de Força)
                </button>
                <p class="rider__hint" [id]="hintId(o, 'push')">{{ pushHint(o) }}</p>
              </div>
              <div class="rider__opt">
                <button
                  matButton="outlined"
                  type="button"
                  data-answer
                  [disabled]="busy()"
                  [attr.aria-describedby]="hintId(o, 'none')"
                  (click)="pick(o, choices.NO_REACTIONS)"
                >
                  Sem reações até o fim do seu próximo turno
                </button>
                <p class="rider__hint" [id]="hintId(o, 'none')">{{ noReactionsHint }}</p>
              </div>
            } @else {
              <div class="rider__opt">
                <button
                  matButton="outlined"
                  type="button"
                  data-answer
                  [disabled]="busy() || o.kiLeft < 1"
                  [attr.aria-describedby]="hintId(o, 'stun')"
                  (click)="pick(o, choices.STUN)"
                >
                  Golpe Atordoante (1 ki)
                </button>
                <p class="rider__hint" [id]="hintId(o, 'stun')">{{ stunHint(o) }}</p>
              </div>
            }
            <button matButton type="button" [disabled]="busy()" (click)="pick(o, choices.DECLINE)">Dispensar</button>
          </div>
        </div>
      </div>
      }
    }
  `,
  styleUrl: './hit-rider-card.scss',
})
export class HitRiderCard {
  readonly offers = input<readonly HitRiderOffer[]>([]);
  readonly combatants = input<readonly Combatant[]>([]);
  readonly busy = input(false);
  /** The campaign, to read the attacker's stat block for a creature's rider (the save's ability); the master's alone. */
  readonly campaignId = input('');
  /** The viewer is the master: only their page draws a reminder. */
  readonly master = input(false);

  /** A combat without a map. */
  readonly noMap = input(false);
  /** The answers of a feature's offers (a push, a pull or a lasting effect), which the page keeps. */
  readonly feature = input<FeatureRiderFlow | null>(null);

  readonly answer = output<RiderPick>();
  /** A reminder was closed and no offer is left to take the focus: the page sends it on. */
  readonly answered = output<void>();

  protected readonly shown = computed(() =>
    (this.offers() ?? []).filter((o) => this.master() || !this.isReminder(o)),
  );
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  /** The reminders already seen (`null` before the first read: one open when the page loads is not news), the newest one
   * that came after, and the ones closed here. */
  private seen: ReadonlySet<string> | null = null;
  private readonly newest = signal('');
  private readonly closing = new Set<string>();
  /** The live region's line: the newest reminder's sentence while it is open. */
  protected readonly said = computed(() =>
    this.shown()
      .filter((o) => o.id === this.newest())
      .map((o) => ({ id: o.id, line: this.reminderLine(o) })),
  );

  /** One card for each offer, but the feature offers of one hit share one, in the order of the server's list. */
  protected readonly cards = computed(() => {
    const over = this.feature()?.over();
    const open = this.shown().filter((o) => !over?.has(o.id));
    const features = open.filter((o) => o.kind === HitRiderKind.FEATURE);
    const twice = (o: HitRiderOffer) =>
      features.some(
        (x) =>
          x.hitId !== o.hitId &&
          x.attackerId === o.attackerId &&
          x.targetId === o.targetId &&
          x.actionKey === o.actionKey,
      );
    return open.flatMap((offer): DrawnCard[] => {
      if (offer.kind !== HitRiderKind.FEATURE) {
        return [{ key: offer.id, offer, hit: null }];
      }
      const offers = features.filter((x) => x.hitId === offer.hitId);
      if (offers[0] !== offer) {
        return [];
      }
      const repeated = offers.find(twice);
      const suffix = repeated ? `${repeated.hitNumber}º acerto` : '';
      const attacker = this.combatants().find((c) => c.id === offer.attackerId);
      const decider = decidedBy(attacker, this.combatants(), this.master());
      const from = decider ? (attacker?.label ?? '') : '';
      return [{ key: offer.hitId, offer, hit: { offers, suffix, decider, from } }];
    });
  });

  protected readonly choices = HitRiderChoice;
  private readonly creatures = inject(CreaturesClient);
  /** What the attacker's stat block says of each creature rider (by the offer's id): the save's ability, the SRD text and the size limit. */
  private readonly abilities = signal<ReadonlyMap<string, string>>(new Map());
  private readonly texts = signal<
    ReadonlyMap<string, { text: string; maxSize: string; restrains: boolean }>
  >(new Map());
  /** Why the stat block could not be read (the offer still reads, without the save's ability and the SRD text). */
  protected readonly error = signal('');
  private readonly asked = new Set<string>();
  private readonly labels = computed(() => new Map(this.combatants().map((c) => [c.id, c.label])));
  protected readonly focus = new RiderFocus(this.host.nativeElement, inject(DOCUMENT));

  constructor() {
    effect(() => {
      const ids = this.shown().map((o) => o.id);
      const reminders = this.shown()
        .filter((o) => this.isReminder(o))
        .map((o) => o.id);
      untracked(() => {
        const fresh = reminders.filter((id) => this.seen && !this.seen.has(id));
        if (fresh.length > 0) {
          this.newest.set(fresh[fresh.length - 1]);
        }
        this.seen = new Set([...(this.seen ?? []), ...reminders]);
        const closed = [...this.closing].filter((id) => !ids.includes(id));
        if (closed.length > 0) {
          closed.forEach((id) => this.closing.delete(id));
          this.moveFocus();
        }
      });
    });
    afterRenderEffect(() => {
      this.cards();
      this.feature()?.note();
      if (!this.busy()) {
        this.focus.keep();
      }
    });
    // A creature's rider names the save's ability, which the offer does not carry: the stat block of its action (kept in memory) has it.
    effect(() => {
      const campaignId = this.campaignId();
      this.combatants(); // a change of them asks again what failed
      const offers = this.offers() ?? [];
      if (offers.length === 0) {
        untracked(() => this.error.set('')); // no offer, no failure to tell
      }
      for (const o of offers) {
        const key = riderOwnerKey(o.actionKey); // an NPC, a character's creature or a druid's form
        if (!campaignId || !this.isCreature(o) || !key || this.asked.has(o.id)) {
          continue;
        }
        this.asked.add(o.id);
        this.creatures.statBlock(campaignId, key).then(
          (block) => {
            this.error.set('');
            const action = block?.actions.find((a) => a.key === o.actionKey);
            const ability = action?.save?.ability;
            const hold = action?.hitCondition;
            if (action && (action.text || hold)) {
              this.texts.update((m) =>
                new Map(m).set(o.id, {
                  text: action.text,
                  maxSize: hold?.maxSize ?? '',
                  restrains: hold?.restrained ?? false,
                }),
              );
            }
            if (ability !== undefined && ability !== Ability.UNSPECIFIED) {
              this.abilities.update((m) => new Map(m).set(o.id, abilityName(ability)));
            }
          },
          (err: unknown) => {
            // The offer reads without the ability; the next change of the offers or the combatants asks again.
            this.asked.delete(o.id);
            this.error.set(combatErrorMessage(err, 'ler a ficha da criatura'));
          },
        );
      }
    });
  }

  protected isReminder(o: HitRiderOffer): boolean {
    return o.kind === HitRiderKind.REMINDER;
  }

  /** What the app leaves to the table (#1637). "O ataque Teia": an article before the name alone would not fit every one. */
  protected reminderLine(o: HitRiderOffer): string {
    const rest = 'O app não faz o resto deste ataque: leia e resolva na mesa.';
    if (o.noDamage) {
      const attack = ['O ataque', o.actionNamePt].filter(Boolean).join(' ');
      return `${attack} acertou e não tem dano. O app não faz o resto: leia e resolva na mesa.`;
    }
    return o.targetAtZero ? `${this.label(o.targetId) || 'O alvo'} caiu a 0 PV. ${rest}` : rest;
  }

  /** "Fechar o lembrete: Drenar força, de Sombra em Brisa": two reminders are told apart. */
  protected closeName(o: HitRiderOffer): string {
    const attacker = this.label(o.attackerId);
    const who = [attacker && `de ${attacker}`, `em ${this.label(o.targetId) || 'o alvo'}`];
    return `Fechar o lembrete: ${this.creatureTitle(o)}, ${who.filter(Boolean).join(' ')}`;
  }

  /** As the other offer cards do: to the next offer's answer, or on to the page. Only when the focus was on a card (or
   * fell to the page with it): an answer from another tab never steals it. */
  private moveFocus(): void {
    const active = document.activeElement;
    if (active && active !== document.body && !this.host.nativeElement.contains(active)) {
      return;
    }
    afterNextRender(
      () => {
        const next = this.host.nativeElement.querySelector<HTMLElement>(
          '[data-answer]:not([disabled])',
        );
        if (next) {
          next.focus();
        } else {
          this.answered.emit();
        }
      },
      { injector: this.injector },
    );
  }

  protected isTableText(o: HitRiderOffer): boolean {
    return textSource(o.actionKey) === 'table';
  }

  protected isCreature(o: HitRiderOffer): boolean {
    return o.kind === HitRiderKind.CREATURE;
  }

  /** The attack's name ("Garras"), or the rider's kind when the offer has none. */
  protected creatureTitle(o: HitRiderOffer): string {
    return o.actionNamePt || 'Efeito do ataque';
  }

  /** "Pedir teste de resistência de Brisa (CD 10, Constituição)" or "Agarrar (CD de fuga 12)", and what a failure gives. */
  protected creatureLine(o: HitRiderOffer): string {
    const target = this.label(o.targetId) || 'o alvo';
    if (o.escapeDc > 0) {
      const condition = o.conditionNamePt
        ? `: ${target} fica ${o.conditionNamePt.toLowerCase()}${this.texts().get(o.id)?.restrains ? ' e impedido' : ''}`
        : '';
      return `Agarrar (CD de fuga ${o.escapeDc})${condition}`;
    }
    const detail = [dcLabel(o.saveDc), this.abilities().get(o.id) ?? ''].filter(Boolean).join(', ');
    const fail = o.conditionNamePt
      ? `. Se falhar: ${o.conditionNamePt}`
      : '. Se falhar: dano extra';
    return `Pedir teste de resistência de ${target}${detail ? ` (${detail})` : ''}${fail}`;
  }

  /** The SRD's text of the action, the master's reminder of the exceptions the plan does not hold (the creature types, the sizes). */
  protected srdText(o: HitRiderOffer): string {
    return this.texts().get(o.id)?.text ?? '';
  }

  /** "Só criaturas até Grande" when the stat block sets the biggest size the effect holds. */
  protected sizeLimit(o: HitRiderOffer): string {
    const max = (this.texts().get(o.id)?.maxSize ?? '').toLowerCase();
    const size = CREATURE_SIZES.find((z) => z.value === max);
    return size ? `Só criaturas até ${size.label.toLowerCase()}` : '';
  }

  protected isOpenHand(o: HitRiderOffer): boolean {
    return o.kind === HitRiderKind.OPEN_HAND;
  }

  protected title(o: HitRiderOffer): string {
    return this.isOpenHand(o) ? 'Técnica da Mão Aberta' : 'Golpe Atordoante';
  }

  protected readonly noReactionsHint =
    'Sem teste de resistência: o alvo não pode usar reações até o fim do seu próximo turno.';

  /** A unique id for the hint a button is described by. */
  protected hintId(o: HitRiderOffer, what: string): string {
    return `rider-${o.id}-${what}`;
  }

  /** "Teste de Destreza CD 14." The DC is the monk's own ki save DC (never an NPC's number, RN-20); left out when the server sends none. */
  private saveText(ability: string, o: HitRiderOffer): string {
    return o.saveDc > 0 ? `Teste de ${ability} CD ${o.saveDc}.` : `Teste de ${ability}.`;
  }

  protected proneHint(o: HitRiderOffer): string {
    return `${this.saveText('Destreza', o)} Se falhar, fica derrubado.`;
  }

  protected pushHint(o: HitRiderOffer): string {
    return `${this.saveText('Força', o)} Se falhar, é empurrado até 4,5 m.`;
  }

  /** What Stunning Strike costs and does; with no ki left, the reason it is off. */
  protected stunHint(o: HitRiderOffer): string {
    const cost =
      o.kiLeft < 1
        ? 'Sem ki: você não tem pontos de ki para gastar.'
        : `Gasta 1 ponto de ki (restam ${o.kiLeft}, ficam ${o.kiLeft - 1}).`;
    return `${cost} ${this.saveText('Constituição', o)} Se falhar, fica atordoado até o fim do seu próximo turno.`;
  }

  protected label(id: string): string {
    return this.labels().get(id) ?? '';
  }

  protected pick(o: HitRiderOffer, choice: HitRiderChoice): void {
    if (this.busy()) {
      return; // `disabledInteractive` keeps the focus on the button and lets the click through
    }
    if (this.isReminder(o)) {
      this.closing.add(o.id);
      this.focus.release(); // `moveFocus` takes it on
    }
    this.answer.emit({ id: o.id, choice });
  }
}
