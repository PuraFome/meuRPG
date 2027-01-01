import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  type Encounter,
  ReactionKind,
  ReactionWaitSchema,
  type ReactionWindow,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { masterWaitNote } from './auto-pass';
import { CastWaitWatch } from './cast-wait';
import { combatant, encounter, reactionWindow } from './combat-testing';
import { awaitedLine, heldReason } from './reaction-bar';

const player = (id: string, label: string) =>
  combatant({ id, label, kind: CombatantKind.PLAYER });

/** In initiative order. */
const combatants = [
  player('t', 'Toren'),
  player('pen', 'Pensantus'),
  player('nael', 'Nael'),
  player('brisa', 'Brisa'),
  player('sal', 'Sálvia'),
  player('elo', 'Elowen'),
  combatant({ id: 'm1', label: 'Mago 1' }),
  combatant({ id: 'hob', label: 'Hobgoblin' }),
];

const labelOf = (id: string) => combatants.find((c) => c.id === id)!.label;

const windowOf = (reactorId: string, over: Record<string, unknown> = {}) =>
  reactionWindow({
    id: `w-${reactorId}`,
    kind: ReactionKind.COUNTERSPELL,
    reactorId,
    reactorLabel: labelOf(reactorId),
    reactorIsPlayer: reactorId !== 'm1' && reactorId !== 'hob',
    ...over,
  } as never);

const late = (reactorId: string) => windowOf(reactorId, { unanswered: true });

/** Repreensão Infernal's aggressor's save: the master's own roll. */
const roll = windowOf('sal', {
  id: 'save',
  kind: ReactionKind.HELLISH_REBUKE,
  secondStep: true,
  prompt: { case: 'hellishRebukeSave', value: { aggressorLabel: 'Hobgoblin' } },
});

/** An opportunity offer and the window the server lists for it. */
function offer(reactorId: string, over: Record<string, unknown> = {}) {
  const id = `o-${reactorId}`;
  return {
    offer: {
      id,
      reactorId,
      reactorLabel: labelOf(reactorId),
      moverId: 'hob',
      forYou: true,
    } as never,
    window: windowOf(reactorId, { id, kind: ReactionKind.OPPORTUNITY, ...over }),
  };
}

function table(windows: ReactionWindow[], offers: ReturnType<typeof offer>[] = []): Encounter {
  return encounter({
    combatants,
    reactionWindows: [...windows, ...offers.map((o) => o.window)],
    opportunityOffers: offers.map((o) => o.offer),
    reactionWait: create(ReactionWaitSchema, { titlePt: 'Esperando o mestre' }),
  } as never);
}

const band = (e: Encounter, left: Record<string, number> = {}) => masterWaitNote(e, left, () => '');

describe('who the table waits for', () => {
  it("puts the master's own roll before a late player, with no clock", () => {
    const e = table([late('pen'), roll]);
    expect(band(e, { 'w-pen': 5 })).toBe('Falta o teste do Hobgoblin e responder por Pensantus');
  });

  it("names a player who is not late next to the master's roll", () => {
    const e = table([windowOf('brisa'), roll]);
    expect(band(e, { 'w-brisa': 5 })).toBe('Falta o teste do Hobgoblin e a reação de Brisa');
  });

  it('names the players of two opportunity offers, by the character, with no clock', () => {
    const e = table([], [offer('brisa'), offer('t')]);
    expect(band(e)).toBe('Esperando a reação de Toren e Brisa');
  });

  it('asks the master to answer for the late player of an offer', () => {
    expect(band(table([], [offer('t', { unanswered: true })]))).toBe('Falta responder por Toren');
  });

  it('joins an offer and a window', () => {
    const e = table([windowOf('brisa')], [offer('t')]);
    expect(band(e)).toBe('Esperando a reação de Toren e Brisa');
  });

  it("joins the master's creature and a player", () => {
    const e = table([windowOf('brisa'), windowOf('m1')]);
    expect(band(e)).toBe('Falta a sua reação (Mago 1) e a reação de Brisa');
  });

  it("joins the master's question and a player", () => {
    const check = windowOf('m1', {
      id: 'check',
      kind: ReactionKind.MASTER_CHECK,
      reactorId: '',
      reactorLabel: '',
    });
    const e = table([check, windowOf('brisa')]);
    expect(band(e)).toBe('Falta a sua resposta e a reação de Brisa');
  });

  it('opens with the group of who comes first in initiative', () => {
    const e = table([late('brisa'), windowOf('t')]);
    expect(band(e)).toBe('Falta a reação de Toren e responder por Brisa');
  });

  it('says how many more when the names do not fit', () => {
    const ids = ['elo', 'sal', 'brisa', 'nael', 'pen', 't'];
    const e = table(ids.map((id) => windowOf(id)));
    expect(band(e)).toBe('Esperando a reação de Toren, Pensantus, Nael, Brisa e mais 2');
  });

  it('counts the ones left out after the roll and both groups', () => {
    const e = table([
      roll,
      late('t'),
      windowOf('pen'),
      windowOf('nael'),
      windowOf('brisa'),
      windowOf('sal'),
    ]);
    expect(band(e)).toBe(
      'Falta o teste do Hobgoblin, responder por Toren e a reação de Pensantus, Nael, Brisa e mais 1',
    );
  });

  it('drops the line that names the readied player alone when another is awaited', () => {
    const readied = windowOf('pen', { kind: ReactionKind.READIED });
    const e = table([readied, windowOf('brisa')]);
    expect(band(e, { 'w-pen': 10, 'w-brisa': 24 })).toBe(
      'Esperando a reação de Pensantus e Brisa · passa sozinho em 10 s',
    );
  });

  it('holds an action with the same sentence when two are awaited', () => {
    const e = table([windowOf('brisa'), windowOf('pen')]);
    expect(heldReason(e)).toBe('Esperando a reação de Pensantus e Brisa.');
  });

  it('says the same on the band, on a sheet and on the card of a cast that waits', () => {
    const e = table([late('pen')], [offer('t')]);
    const said = 'Falta a reação de Toren e responder por Pensantus';
    expect(band(e)).toBe(said);
    expect(awaitedLine(e, true)).toBe(`${said}.`);
    const card = new CastWaitWatch(() => e, true);
    card.hold({ before: e, casterId: 't', release: false });
    expect(card.card()?.title).toBe(said);
  });
});
