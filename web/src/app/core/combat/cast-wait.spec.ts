import { create } from '@bufbuild/protobuf';

import {
  EncounterStatus,
  HeldRollOfferSchema,
  ReactionWaitSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { type CastWait, CastWaitWatch, castWaitState } from './cast-wait';
import { combatant, encounter } from './combat-testing';

const wait = create(ReactionWaitSchema, { titlePt: 'Esperando o mestre' });
const caster = (over: Record<string, unknown> = {}) =>
  combatant({ id: 'p', label: 'Elowen', mine: true, ...over });
const at = (over: Record<string, unknown> = {}, who = caster()) =>
  encounter({ id: 'e', reactionWait: wait, combatants: [who], ...over } as never);

const held = (release = false, encounterAt = at()): CastWait => ({
  encounter: encounterAt,
  casterId: 'p',
  release,
});

const kind = (w: CastWait, now: ReturnType<typeof at> | null) => castWaitState(w, now).kind;

describe('castWaitState', () => {
  it('waits on the combat of the cast, whatever it says of the wait', () => {
    const w = held(false, at({ reactionWait: undefined }));
    expect(kind(w, w.encounter)).toBe('waiting');
  });

  it('waits while a newer combat still waits and the caster used nothing', () => {
    expect(kind(held(), at())).toBe('waiting');
  });

  it('is answered by a newer combat with no reaction_wait', () => {
    expect(kind(held(), at({ reactionWait: undefined }))).toBe('answered');
  });

  it.each([
    ['action', { actionUsed: true }],
    ['bonus action', { bonusActionUsed: true }],
  ])('is answered by the %s used since the cast, even with another wait open', (_, over) => {
    expect(kind(held(), at({}, caster(over)))).toBe('answered');
  });

  it('keeps waiting for what was already used at the cast', () => {
    const w = held(false, at({}, caster({ actionUsed: true })));
    expect(kind(w, at({}, caster({ actionUsed: true })))).toBe('waiting');
  });

  it('reads the reaction for a release, and only for a release', () => {
    const used = at({}, caster({ reactionUsed: true }));
    expect(kind(held(true), used)).toBe('answered');
    expect(kind(held(false), used)).toBe('waiting');
    expect(kind(held(true), at({}, caster({ actionUsed: true })))).toBe('waiting');
  });

  it("asks the caster's own d20 before anything else", () => {
    const offer = create(HeldRollOfferSchema, { holdId: 'h1' });
    const state = castWaitState(
      held(),
      at({ reactionWait: undefined }, caster({ heldRollOffer: offer })),
    );
    expect(state).toEqual({ kind: 'question', offer });
  });

  it.each([
    ['no combat', null],
    ['a combat that ended', at({ status: EncounterStatus.ENDED })],
    ['another combat', at({ id: 'other' })],
  ])('is over with %s', (_, now) => {
    expect(kind(held(), now)).toBe('ended');
  });
});

describe('CastWaitWatch', () => {
  it('has no card before a cast is held, then says the same words to any player, a release ending at "responder."', () => {
    const now = at();
    const watch = new CastWaitWatch(() => now, false);
    expect(watch.card()).toBeNull();
    watch.hold(held(false, now));
    expect(watch.card()).toEqual({
      icon: 'hourglass_top',
      title: 'Esperando o mestre',
      detail: 'A sua conjuração se resolve quando ele responder. Nada foi gasto até lá.',
    });
    const release = new CastWaitWatch(() => now, false);
    release.hold(held(true, now));
    expect(release.card()?.detail).toBe('A sua conjuração se resolve quando ele responder.');
  });

  it('says the same whatever holds the cast', () => {
    const cards = [
      'Esperando o mestre',
      'Esperando a reação de Sálvia',
      'Esperando a reação de Mago',
    ].map((titlePt) => {
      const now = at({ reactionWait: create(ReactionWaitSchema, { titlePt }) });
      const watch = new CastWaitWatch(() => now, false);
      watch.hold(held(false, now));
      return watch.card();
    });
    expect(cards[1]).toEqual(cards[0]);
    expect(cards[2]).toEqual(cards[0]);
  });

  it("gives the master the server's title, or a plain one, and the master's line", () => {
    const named = at({
      reactionWait: create(ReactionWaitSchema, { titlePt: 'Esperando a reação de Elowen' }),
    });
    const master = new CastWaitWatch(() => named, true);
    master.hold(held(false, named));
    expect(master.card()).toEqual({
      icon: 'hourglass_top',
      title: 'Esperando a reação de Elowen',
      detail: 'Nada foi gasto até a resposta. A pergunta está em “Reações a uma magia”, no turno.',
    });
    const quiet = at({ reactionWait: undefined });
    const other = new CastWaitWatch(() => quiet, true);
    other.hold(held(false, quiet));
    expect(other.card()?.title).toBe('Esperando uma resposta');
  });

  it('says the answer came, and off turn says to go back to the session', () => {
    const cast = at();
    const done = at({ reactionWait: undefined });
    for (const [release, detail] of [
      [false, 'Volte à sua vez para ver como ficou.'],
      [true, 'Volte à sessão para ver como ficou.'],
    ] as const) {
      const watch = new CastWaitWatch(() => done, false);
      watch.hold(held(release, cast));
      expect(watch.card()).toEqual({ icon: 'info', title: 'A resposta veio', detail });
    }
  });
});
