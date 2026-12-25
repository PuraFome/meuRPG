import {
  CombatantKind,
  EncounterMode,
  HitRiderChoice,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant } from '../../../core/combat/combat-testing';
import { leftToDecide } from '../../../core/combat/feature-rider-text';
import { brisa, fight, g1, g2, type Offer, offer, open, plain } from './combat-view-riders-testing';

// The push or the pull of a hit of a table creature (#874): its owner answers, and the card names the creature.

const nadia = { ...brisa, label: 'Nádia' };

const creature = (label: string) =>
  combatant({ id: 'c', label, kind: CombatantKind.CREATURE, ownerCharacterId: 'mc' });

const hit = (over: Parameters<typeof offer>[0] = {}): Offer =>
  offer({
    attackerId: 'c',
    actionKey: 'attack:disparo@mesa',
    actionNamePt: 'Empurrão',
    maxFt: 5,
    ...over,
  });

const pulled = () =>
  hit({ actionNamePt: 'Puxão', choice: HitRiderChoice.PULL, actionKey: 'attack:gancho@mesa' });

const mount = (riders: Offer[], label = 'Canhão', over: object = {}, master = false) =>
  open(riders, {
    master,
    over: {
      combatants: [{ ...nadia, mine: !master }, g1, g2, creature(label)],
      ...over,
    },
  });

describe("CombatView: the card of a creature's push or pull (#874)", () => {
  it('names the creature in the title, with one distance in the sentence and no table mark', async () => {
    const { cards, button, tap, sent } = await mount([hit()]);
    const [card] = cards();
    expect(card.getAttribute('aria-label')).toBe('Canhão: empurrão em Goblin 2');
    expect(plain(card.querySelector('.rider__text strong')!.textContent)).toBe('Canhão: empurrão');
    expect(plain(card.querySelector('.rider__text')!.textContent)).toBe(
      'Canhão: empurrão em Goblin 2',
    );
    expect(plain(card.querySelector('.rider__hint')!.textContent)).toBe(
      'Empurra 1,5 m em linha reta, para longe do Canhão. Para antes de uma parede ou de uma criatura.',
    );
    expect(plain(card.textContent)).not.toContain('para longe de você');
    expect(plain(card.textContent)).not.toContain('Da mesa');
    expect(card.querySelector('[role="radiogroup"]')).toBeNull();
    expect(button('Dispensar', card)).toBeDefined();
    await tap(button('Empurrar 1,5 m', card));
    expect(sent()).toEqual([['r1', HitRiderChoice.PUSH, undefined]]);
  });

  it('leaves the distance out of the sentence when one is chosen', async () => {
    const { cards } = await mount([hit({ maxFt: 10 })]);
    expect(plain(cards()[0].textContent)).toContain('Empurra em linha reta, para longe do Canhão.');
    expect(cards()[0].querySelector('[role="radiogroup"]')).not.toBeNull();
  });

  it.each([
    [pulled(), 'Canhão', 'Puxa 1,5 m em linha reta, na direção do Canhão.'],
    [hit(), 'Balista', 'Empurra 1,5 m em linha reta, para longe da Balista.'],
  ])('writes the article of the creature (%#)', async (o, label, said) => {
    const { cards } = await mount([o], label);
    expect(plain(cards()[0].textContent)).toContain(said);
  });

  it("has the same title on the master's card, who reads who decides", async () => {
    const { cards } = await mount([hit()], 'Canhão', {}, true);
    const [card] = cards();
    expect(card.getAttribute('aria-label')).toBe('Canhão: empurrão em Goblin 2');
    expect(plain(card.querySelector('.rider__text strong')!.textContent)).toBe('Canhão: empurrão');
    expect(plain(card.textContent)).toContain('para longe do Canhão.');
    expect(plain(card.textContent)).toContain('Nádia decide. Você pode responder por Nádia.');
  });

  it('says which hit when two are open on one target', async () => {
    const { cards } = await mount([hit(), hit({ id: 'r3', hitId: 'h2', hitNumber: 2 })]);
    expect(cards().map((c) => c.getAttribute('aria-label'))).toEqual([
      'Canhão: empurrão em Goblin 2, 1º acerto',
      'Canhão: empurrão em Goblin 2, 2º acerto',
    ]);
  });

  it('keeps the sentences of a save and of a fight without a map', async () => {
    const saved = await mount([hit({ saveAbility: 'str', saveDc: 13 })]);
    expect(plain(saved.cards()[0].textContent)).toContain(
      'Teste de Força CD 13. Se falhar, é empurrado até 1,5 m.',
    );
    const theatre = await mount([hit()], 'Canhão', { mode: EncounterMode.THEATRE });
    expect(plain(theatre.cards()[0].textContent)).toContain(
      'O combate não tem mapa: o mestre posiciona a criatura.',
    );
  });

  it("says what is left to decide by the push's own word", () => {
    const e = fight([hit()], { combatants: [nadia, g1, g2, creature('Canhão')] });
    expect(leftToDecide(e, 'c')).toBe('empurrão');
  });
});
