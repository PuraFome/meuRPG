// A hit on the player's character while a creature's tab is open (#1920): the character's line under the creature's card says it.
import { CombatantKind } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

const plain = (e: Element | null) => (e?.textContent ?? '').replace(/\s+/g, ' ').trim();

const pen = combatant({
  id: 'p',
  label: 'Pensantus',
  kind: CombatantKind.PLAYER,
  characterId: 'pen-c',
  mine: true,
  placed: false,
  hitPointsCurrent: 19,
  hitPointsMax: 23,
});
const wolf = combatant({
  id: 'w',
  label: 'Lobo 1',
  kind: CombatantKind.CREATURE,
  controlledByMe: true,
  ownerCharacterId: 'pen-c',
  monsterKey: 'monster:wolf',
  placed: false,
});
const goblin = combatant({ id: 'g', label: 'Goblin 1', placed: false });

describe('CombatView, a hit while a creature’s tab is open', () => {
  const text = 'O Goblin 1 acertou você: 5 de dano cortante.';

  it('says it on the character’s line under the creature’s card, once', async () => {
    const view = mountCombatView({
      enc: encounter({ combatants: [pen, goblin, wolf], currentCombatantId: 'w' }),
      creatures: { statBlock: async () => ({ armorClass: 13 }) },
    });
    await settle(view.fixture);
    expect(view.el.querySelector('app-creature-hero')).not.toBeNull();
    const line = () => view.el.querySelector('app-own-numbers');
    expect(line()?.getAttribute('role')).toBe('status');
    expect(plain(line())).toContain('PV 19 de 23');
    expect(view.state.numbersSaid()).toBe('card');
    // Whose numbers they are, for the eye: what a screen reader is told of them stays as it was.
    const name = () => view.el.querySelector('[data-testid=numbers-of]');
    expect(plain(name())).toBe('Pensantus');
    expect(name()?.getAttribute('aria-hidden')).toBe('true');
    expect(line()?.contains(name())).toBe(false);

    view.state.hurt.set({ id: '1', text });
    await settle(view.fixture);
    expect(plain(line())).toContain(text);
    expect(plain(name())).toBe('Pensantus');
    view.state.hurt.set('correction');
    await settle(view.fixture);
    expect(plain(line())).toContain('O mestre ajustou os seus PV.');

    // The character's tab has its own card, and the same line only once.
    const tab = (name: string) =>
      [...view.el.querySelectorAll<HTMLElement>('app-mine-tabs button')].find((b) =>
        plain(b).includes(name),
      )!;
    for (const name of ['Pensantus', 'Lobo 1']) {
      tab(name).click();
      await settle(view.fixture);
      expect(view.el.querySelectorAll('app-own-numbers')).toHaveLength(1);
      expect(view.state.numbersSaid()).toBe('card');
    }
  });
});
