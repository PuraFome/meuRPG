import { Code, ConnectError } from '@connectrpc/connect';

import { type Encounter, EncounterBlockedReason } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from '../../core/combat/combat-client';
import type { JoinSpec, MonsterHp } from '../../core/combat/combat-client-types';
import { encounterBlocked } from '../../core/combat/combat-errors';
import { ActionKey } from '../../core/connect/idempotency';
import { namesList } from '../../core/effects/effects-text';
import type { PickedMonster } from './start-combat.types';

/** No answer from the server: the call may have been made, so it is repeated as it was. */
const NO_ANSWER: readonly Code[] = [
  Code.Unavailable,
  Code.Unknown,
  Code.DeadlineExceeded,
  Code.Canceled,
  Code.Internal,
];

/** The server answered and said no, so what the dialog shows may be old. */
export function wasRefused(err: unknown): boolean {
  return !NO_ANSWER.includes(ConnectError.from(err, Code.Unavailable).code);
}

/** "Jabuti já está no combate. Nada foi mudado.", or `null` when the refusal is another or nobody can be named. */
export function alreadyInFightText(err: unknown, names: readonly string[]): string | null {
  const reason = encounterBlocked(err)?.reason;
  if (reason !== EncounterBlockedReason.CHARACTER_ALREADY_IN_FIGHT || names.length === 0) {
    return null;
  }
  const verb = names.length > 1 ? 'estão' : 'está';
  return `${namesList(names)} já ${verb} no combate. Nada foi mudado.`;
}

/** What "Adicionar" sends, with the dialog told of each part as it enters. */
export interface Addition {
  readonly specs: readonly JoinSpec[];
  readonly monsters: readonly PickedMonster[];
  readonly hp: MonsterHp;
  readonly hidden: boolean;
  readonly entered: (specs: readonly JoinSpec[], encounter: Encounter) => void;
  readonly monsterEntered: (key: string) => void;
}

/** The calls of one dialog's "Adicionar": the characters and NPCs through `AddCombatants`, then each picked creature through
 * `AddMonsters`. The keys stay while the dialog is open, so a try after a lost answer enters nobody twice. */
export class FightAdder {
  private readonly addKey = new ActionKey();
  /** One key per picked creature (`AddMonsters`). */
  private readonly monsterKeys = new Map<string, ActionKey>();

  constructor(
    private readonly combat: CombatClient,
    private readonly campaignId: string,
    private readonly encounterId: string,
  ) {}

  /** Answers with the last encounter. */
  async send(a: Addition): Promise<Encounter | undefined> {
    let last: Encounter | undefined;
    if (a.specs.length > 0) {
      const key = this.addKey.keyFor([this.encounterId, a.specs]);
      last = await this.combat.moves.add(this.campaignId, this.encounterId, a.specs, key);
      a.entered(a.specs, last);
    }
    for (const m of a.monsters) {
      const add = {
        creatureKey: m.key,
        count: m.count,
        name: '',
        hp: a.hp,
        hidden: a.hidden,
      };
      let key = this.monsterKeys.get(m.key);
      if (!key) {
        key = new ActionKey();
        this.monsterKeys.set(m.key, key);
      }
      const made = await this.combat.turn.addMonsters(
        this.campaignId,
        this.encounterId,
        add,
        key.keyFor([this.encounterId, add]),
      );
      last = made.encounter;
      // The same creature picked again is another addition, not a repeat of this one.
      this.monsterKeys.delete(m.key);
      a.monsterEntered(m.key);
    }
    return last;
  }
}
