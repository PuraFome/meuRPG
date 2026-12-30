// What the dialog "Corrigir a iniciativa" says (#1668). The place, the round and the reason are the server's dry run; this
// only puts them in words.
import {
  type Combatant,
  type InitiativeCorrection,
  InitiativeCorrection_Change as Change,
  InitiativeCorrection_Reason as Reason,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { listNames } from '../../../../core/combat/joint-turn';
import { isPlayer } from '../../../../core/combat/combat-view';
import { manyOf, ofOne } from '../../../../core/combat/initiative-fix';
import { article } from '../../../../core/format/article';

export interface CorrectionLine {
  readonly icon: string;
  /** The bold start of the line; `''` while the server has not answered. */
  readonly when: string;
  readonly where: string;
}

export const CHECKING: CorrectionLine = {
  icon: 'hourglass_empty',
  when: '',
  where: 'Conferindo o lugar na ordem...',
};

/** The creatures of one casting that the correction moves with `c`, itself among them. */
function casting(c: Combatant, all: readonly Combatant[]): number {
  return c.summonGroupId
    ? all.filter((x) => x.summonGroupId === c.summonGroupId && !x.defeated).length
    : 1;
}

/** "Corrigir a iniciativa de Toren", "do Goblin 1", "dos Lobos Sombrios". */
export function correctionTitle(c: Combatant, all: readonly Combatant[]): string {
  if (casting(c, all) <= 1) {
    return `Corrigir a iniciativa ${ofOne(c)}`;
  }
  const many = manyOf(c.label);
  return `Corrigir a iniciativa ${many.feminine ? 'das' : 'dos'} ${many.name}`;
}

/** "Toren" for a player's character, "o Goblin 1" for a creature. */
function named(c: Combatant): string {
  return isPlayer(c) ? c.label : `${article(c.label)} ${c.label}`;
}

const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

interface Subject {
  readonly name: string;
  readonly several: boolean;
  readonly feminine: boolean;
}

function subject(c: Combatant, together: number): Subject {
  if (together <= 1) {
    return { name: capital(named(c)), several: false, feminine: false };
  }
  const many = manyOf(c.label);
  const art = many.feminine ? 'As' : 'Os';
  return { name: `${art} ${together} ${many.name}`, several: true, feminine: many.feminine };
}

/** "entre Folha e o Goblin 1", "em primeiro, antes de Folha", "por último, depois do Goblin 2". */
function place(a: InitiativeCorrection, all: readonly Combatant[]): string {
  const after = all.find((x) => x.id === a.afterId);
  const before = all.find((x) => x.id === a.beforeId);
  if (after && before) {
    return `entre ${named(after)} e ${named(before)}`;
  }
  if (before) {
    return `em primeiro, antes ${ofOne(before)}`;
  }
  return after ? `por último, depois ${ofOne(after)}` : '';
}

/** Where it goes: the shared turn takes the place's words, and the reason with them. */
function whereSaid(c: Combatant, a: InitiativeCorrection, all: readonly Combatant[]): string {
  const who = subject(c, a.together);
  const sharing = a.sharesIds.flatMap((id) => all.filter((x) => x.id === id));
  const at = place(a, all);
  const sentences: string[] = [];
  if (who.several) {
    const moved = `${who.name} dividem uma rolagem e mudam juntos`;
    if (sharing.length > 0) {
      sentences.push(`${moved}: agem no mesmo turno que ${listNames(sharing.map(named))}.`);
    } else {
      sentences.push(at ? `${moved}: ficam ${at}.` : `${moved}.`);
    }
  } else if (sharing.length > 0) {
    sentences.push(`${capital(listNames([c, ...sharing].map(named)))} agem no mesmo turno.`);
  } else if (at) {
    sentences.push(`${who.name} fica ${at}.`);
  }
  const acted = `${who.name} já ${who.several ? 'agiram' : 'agiu'} nesta rodada.`;
  if (a.fromRound === 0) {
    if (a.acted) {
      sentences.push(acted);
    }
  } else if (sharing.length === 0) {
    const turnOf = who.several
      ? `${who.feminine ? 'das' : 'dos'} ${manyOf(c.label).name}`
      : ofOne(c);
    sentences.push(
      {
        [Reason.UNSPECIFIED]: '',
        [Reason.PLACE_PASSED]: 'Esse lugar já passou.',
        [Reason.ACTED]: acted,
        [Reason.ON_TURN]: `Agora é a vez ${turnOf}.`,
      }[a.reason],
    );
  }
  if (a.firstNextRound) {
    sentences.push(`${who.name} ${who.several ? 'agem' : 'age'} na próxima rodada.`);
  }
  return sentences.filter((s) => s !== '').join(' ');
}

/** The line of the server's answer about correcting `c` to `total`. */
export function correctionLine(
  c: Combatant,
  total: number,
  a: InitiativeCorrection,
  all: readonly Combatant[],
): CorrectionLine {
  const retype = 'Digite o total certo.';
  switch (a.change) {
    case Change.SAME: {
      const who = subject(c, a.together);
      const has = who.several ? 'têm' : 'tem';
      return { icon: 'edit', when: `${who.name} já ${has} ${total}.`, where: retype };
    }
    case Change.SAME_AS_WAITING:
      // The round of the correction that waits: the answer's own `from_round` may be 0 here.
      return {
        icon: 'edit',
        when: `${total} já espera a rodada ${c.initiativeNextRound}.`,
        where: retype,
      };
    case Change.TAKES_BACK:
      return {
        icon: 'undo',
        when: `Volta a valer ${total}.`,
        where: `A correção para ${c.initiativeNext} sai.`,
      };
    default: {
      const where = whereSaid(c, a, all);
      if (a.fromRound > 0) {
        return { icon: 'schedule', when: `Vale a partir da rodada ${a.fromRound}.`, where };
      }
      const icon = a.sharesIds.length > 0 ? 'link' : 'check_circle';
      return { icon, when: 'Vale agora.', where };
    }
  }
}
