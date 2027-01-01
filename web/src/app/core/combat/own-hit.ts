import { article } from '../format/article';

/** The latest attack that hurt the player's own character, as the server told it to them (`attack_hit`). */
export interface OwnHit {
  /** The pending damage that was applied, so a hit is announced once. */
  readonly id: string;
  /** "A Espada voadora 2 acertou você: 9 de dano cortante.", without what the temporary hit points took. */
  readonly text: string;
  readonly amount?: number;
  /** How much of `amount` the temporary hit points took. */
  readonly temporaryTaken?: number;
}

/** What `attack_hit` carries (play.proto). */
export interface AttackHit {
  readonly id: string;
  /** The attacker's name; empty when it is hidden from this player or nobody rolled an attack. */
  readonly actorLabel: string;
  readonly amount: number;
  /** "cortante", "fogo"; empty when the hit has no type. */
  readonly damageTypePt: string;
  /** A trap, an effect, a spell with a save: the sentence names nobody. */
  readonly noAttackRoll: boolean;
  readonly temporaryTaken: number;
}

/** "dano cortante", "dano de fogo". */
function damageWords(typePt: string): string {
  const name = typePt.toLowerCase();
  if (!name) {
    return 'dano';
  }
  return /^(cortante|perfurante|contundente)$/.test(name) ? `dano ${name}` : `dano de ${name}`;
}

/** The sentence the sheet says for a damage that landed: "A Espada voadora 2 acertou você: 9 de dano cortante.".
 * A hidden attacker is "Alguém": the player is told they were hit, not by what. With no attack roll it names nobody:
 * "Você levou 14 de dano de fogo.". */
export function ownHitOf(hit: AttackHit): OwnHit {
  const who = hit.actorLabel
    ? `${article(hit.actorLabel) === 'a' ? 'A' : 'O'} ${hit.actorLabel}`
    : 'Alguém';
  const blow = `${hit.amount} de ${damageWords(hit.damageTypePt)}.`;
  return {
    id: hit.id,
    text: hit.noAttackRoll ? `Você levou ${blow}` : `${who} acertou você: ${blow}`,
    amount: hit.amount,
    temporaryTaken: hit.temporaryTaken,
  };
}

/** What the page says of it: an attack's sentence, or that the master changed the hit points. */
export function hitSentence(hurt: OwnHit | 'correction', temporaryLeft: number): string {
  return hurt === 'correction'
    ? 'O mestre ajustou os seus PV.'
    : ownHitSentence(hurt, temporaryLeft);
}

/** What the temporary hit points took of a damage: "", ", 8 nos PV temporários" or ", tudo nos PV temporários". */
export function temporaryTakenWords(amount: number, taken: number): string {
  if (taken <= 0) {
    return '';
  }
  return taken >= amount ? ', tudo nos PV temporários' : `, ${taken} nos PV temporários`;
}

/** The whole sentence of a hit, with what the temporary hit points took and, when they took it all, what is left of
 * them: "..., tudo nos PV temporários (restam 3).". */
export function ownHitSentence(hit: OwnHit, temporaryLeft: number): string {
  const { amount = 0, temporaryTaken = 0 } = hit;
  const words = temporaryTakenWords(amount, temporaryTaken);
  const all = words !== '' && temporaryTaken >= amount;
  const rest = temporaryLeft === 1 ? 'resta 1' : `restam ${temporaryLeft}`;
  const left = all && temporaryLeft > 0 ? ` (${rest})` : '';
  return `${hit.text.slice(0, -1)}${words}${left}.`;
}
