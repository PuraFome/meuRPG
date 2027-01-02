import {
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant, Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { article } from '../../../../core/combat/combat-log';
import { combatantInitial, isPlayer } from '../../../../core/combat/combat-view';
import { isCreature, kindWord, ofOwner } from '../../../../core/combat/creature-names';
import {
  type JointTurn,
  jointTurn,
  listNames,
  missingLine,
  partEconomy,
  turnMembers,
} from '../../../../core/combat/joint-turn';
import { turnOf } from '../../../../core/combat/turn-options-state';
import { CombatantToken } from '../../../../shared/combatant-token/combatant-token';
import type { CombatantInfo } from '../combat-info';
import { MasterHides } from '../contest-master/master-hides';
import { SURPRISED_MARK } from '../../../../core/combat/surprise';
import { EndPart } from './end-part';
import { PartState } from './part-state';
import { combatantArmorClass } from '../../../../core/combat/combat-effects';

/**
 * The master's card of a joint turn (E8-01, states 4 and 6): one block per
 * member of the group on turn, with its state in a word and an icon and what
 * it still has, and "Encerrar a parte da Brisa" in the block of each one who
 * still acts, so the master ends the part of a player who is away. For the
 * member the master acts for, with beams, strikes or attacks still to make, that button
 * asks first with the player's question (`EndPart`). There is no
 * "end the group's turn": it passes by itself when the last part ends. A live
 * line says who is missing and, when the turn passes, "A vez passou para ...".
 * It takes the place of the NPC card while a group of two or more is on turn;
 * a turn of one never shows it.
 */
@Component({
  selector: 'app-joint-card',
  imports: [CombatantToken, EndPart, MatButtonModule, MatIconModule, PartState],
  templateUrl: './joint-card.html',
  styleUrl: './joint-card.scss',
})
export class JointCard {
  readonly encounter = input.required<Encounter>();
  readonly info = input<ReadonlyMap<string, CombatantInfo>>(new Map());
  readonly busy = input(false);
  /** The combatant id of the member the master acts for, or `''`. */
  readonly actingId = input('');
  /** What that member still has to make, beams, strikes or attacks of the action, as a sentence; `''` for none. */
  readonly actingStillToMake = input('');
  /** That member's options are being read again after a change: no part of theirs ends on the old ones. */
  readonly actingSettling = input(false);
  /** "Encerrar a parte da Brisa": the member's combatant ID. */
  readonly endPart = output<string>();

  private readonly part = viewChild(EndPart);
  /** The person already pressed: the options that show nothing left do not take the button, or what was pressed, away. */
  protected readonly held = computed(() => this.part()?.holding() ?? false);
  protected readonly joint = computed<JointTurn | null>(() => jointTurn(this.encounter()));
  protected readonly title = computed(
    () => `Turno conjunto: ${listNames((this.joint()?.members ?? []).map((m) => m.label))}`,
  );
  protected readonly missing = computed(() => {
    const j = this.joint();
    return j
      ? missingLine(
          j.acting.map((m) => m.label),
          false,
        )
      : '';
  });
  /** The line the screen reader hears when the turn moves on. */
  private readonly passedTo = signal('');
  protected readonly live = computed(() => this.missing() || this.passedTo());

  constructor() {
    // When the joint turn passes, the line says who has the turn now; it goes when that turn is over too. A group that loses
    // a member has not passed its turn (`turnOf`).
    let wasJoint = false;
    let announced = '';
    let turn = '';
    effect(() => {
      const joint = this.joint();
      const e = this.encounter();
      untracked(() => {
        const before = turn;
        turn = turnOf(e, before);
        if (joint) {
          wasJoint = true;
          announced = '';
          this.passedTo.set('');
        } else if (wasJoint && turn !== before) {
          wasJoint = false;
          const next = turnMembers(e);
          announced = next.length > 0 ? turn : '';
          this.passedTo.set(
            next.length > 0 ? `A vez passou para ${listNames(next.map((m) => m.label))}` : '',
          );
        } else if (announced !== turn) {
          announced = '';
          this.passedTo.set('');
        }
      });
    });
  }

  private readonly hides = inject(MasterHides);

  protected initial(c: Combatant): string {
    return combatantInitial(c.label);
  }

  protected npc(c: Combatant): boolean {
    return !isPlayer(c) && !isCreature(c);
  }

  protected creature(c: Combatant): boolean {
    return isCreature(c);
  }

  protected sub(c: Combatant): string {
    const info = this.info().get(c.characterId);
    const surprised = this.hides.isSurprised(c.id) ? SURPRISED_MARK : '';
    const shown = combatantArmorClass(c);
    const ac = shown === undefined ? '' : `CA ${shown}`;
    if (isCreature(c)) {
      return [surprised, kindWord(c), ac, ofOwner(this.encounter(), c)].filter(Boolean).join(' · ');
    }
    const first = isPlayer(c) ? (info?.classSummary ?? '') : (info?.kindLabel ?? 'NPC');
    return [surprised, first, ac].filter(Boolean).join(' · ');
  }

  protected chips(c: Combatant): { name: string; word: string; used: boolean }[] {
    const e = partEconomy(c);
    if (this.hides.isSurprised(c.id)) {
      return ['Ação', 'Ação bônus', 'Reação', 'Movimento'].map((name) => ({
        name,
        word: 'Indisponível',
        used: true,
      }));
    }
    return [
      { name: 'Ação', word: c.actionUsed ? 'Usada' : 'Disponível', used: c.actionUsed },
      {
        name: 'Ação bônus',
        word: c.bonusActionUsed ? 'Usada' : 'Disponível',
        used: c.bonusActionUsed,
      },
      { name: 'Reação', word: c.reactionUsed ? 'Usada' : 'Disponível', used: c.reactionUsed },
      {
        name: 'Movimento',
        word: e.movement ? `Restam ${e.movement}` : 'Sem movimento',
        used: !e.movement,
      },
    ];
  }

  /** "Encerrar a parte da Brisa". */
  protected endLabel(c: Combatant): string {
    return `Encerrar a parte ${article(c.label) === 'a' ? 'da' : 'do'} ${c.label}`;
  }

  protected ended(c: Combatant): boolean {
    return c.turnPartEnded;
  }
}
