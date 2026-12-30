import { TestBed } from '@angular/core/testing';

import { create } from '@bufbuild/protobuf';

import { CombatantKind, LeftCharacterSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { textOf } from '../../../../core/format/text-testing';
import { TurnPanel } from './turn-panel';

describe('TurnPanel, for the player whose character left the fight (#1662)', () => {
  const pensantus = combatant({ id: 'pen', label: 'Pensantus', kind: CombatantKind.PLAYER });

  function card(creatures: string[], over: Parameters<typeof encounter>[0] = {}) {
    const fixture = TestBed.createComponent(TurnPanel);
    fixture.componentRef.setInput(
      'encounter',
      encounter({
        combatants: [pensantus],
        currentCombatantId: 'pen',
        round: 2,
        leftCharacters: [
          create(LeftCharacterSchema, { characterId: 'ct', label: 'Toren', creatures }),
        ],
        ...over,
      }),
    );
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('says they left in place of the turn, with the turn in the small line', () => {
    const el = card([]);
    expect(textOf(el.querySelector('.turn__kicker'))).toBe('Combate · Rodada 2 · Vez do Pensantus');
    expect(textOf(el.querySelector('.turn__title'))).toBe('Toren saiu do combate');
    expect(textOf(el.querySelector('.turn__next'))).toBe(
      'Os PV e os efeitos ficam com Toren. Se Toren voltar ao combate, você rola a iniciativa aqui.',
    );
    expect(el.querySelector('app-order-strip')).not.toBeNull();
  });

  it('counts the creatures that left, and says "Vez do mestre" of a turn not seen', () => {
    const el = card(['Lobo Sombrio 1', 'Lobo Sombrio 2', 'Lobo Sombrio 3'], {
      masterTurn: true,
      currentCombatantId: '',
    });
    expect(textOf(el.querySelector('.turn__title'))).toBe(
      'Toren e os 3 Lobos Sombrios saíram do combate',
    );
    expect(textOf(el.querySelector('.turn__kicker'))).toBe('Combate · Rodada 2 · Vez do mestre');
  });

  const left = (characterId: string, label: string) =>
    create(LeftCharacterSchema, { characterId, label, creatures: [] });

  it('shows the latest one of theirs that left', () => {
    const el = card([], { leftCharacters: [left('ct', 'Toren'), left('cs', 'Salvia')] });
    expect(textOf(el.querySelector('.turn__title'))).toBe('Salvia saiu do combate');
  });

  it('says nothing of it once the character is back, whatever else of theirs is still out', () => {
    const toren = combatant({ id: 't', label: 'Toren', kind: CombatantKind.PLAYER, mine: true });
    const el = card([], {
      combatants: [pensantus, toren],
      leftCharacters: [left('cb', 'Brakk')],
    });
    expect(textOf(el)).not.toContain('saiu do combate');
  });
});
