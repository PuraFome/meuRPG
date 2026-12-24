import { TestBed } from '@angular/core/testing';
import { Code, ConnectError } from '@connectrpc/connect';

import { PendingDamageStatus } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { GENERIC_FAILURE } from '../../../../core/connect/connect-errors';
import { PendingDamages } from './pending-damages';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

describe("PendingDamages: the second creature of the master's own roll (#868)", () => {
  const pending = {
    id: 'p1',
    attackerId: 'cap',
    targetId: 'g1',
    status: PendingDamageStatus.AWAITING_ROLL,
    diceCount: 1,
    diceSides: 8,
    bonus: 3,
    damageTypePt: 'cortante',
    parts: [],
    secondCreatures: [
      { combatantId: 'br', label: 'Brasa', ally: false, player: true },
      { combatantId: 'to', label: 'Toren', ally: false, player: true },
    ],
    secondDice: { diceCount: 1, diceSides: 8, bonus: 2, damageTypePt: 'fogo' },
    secondWithinFt: 5,
  } as never;

  function open(rollDamage = vi.fn(), damage = pending, turnOptions = vi.fn()) {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ rollDamage, turnOptions }) },
      ],
    });
    const fixture = TestBed.createComponent(PendingDamages);
    fixture.componentRef.setInput('pendings', [damage]);
    fixture.componentRef.setInput('applied', []);
    fixture.componentRef.setInput(
      'encounter',
      encounter({
        combatants: [
          combatant({ id: 'cap', label: 'Capitão Goblin' }),
          combatant({ id: 'g1', label: 'Goblin 1' }),
        ],
      } as never),
    );
    fixture.componentRef.setInput('campaignId', 'camp');
    fixture.componentRef.setInput('state', new CombatState());
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const button = (name = 'no app') =>
      Array.from(el.querySelectorAll('button')).find((b) => plain(b.textContent).includes(name))!;
    const choose = async (name: string) => {
      Array.from(el.querySelectorAll('app-choice-cards label'))
        .find((l) => plain(l.textContent).startsWith(name))!
        .querySelector('input')!
        .click();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    const settle = async () => {
      await fixture.whenStable();
      fixture.detectChanges();
    };
    return { el, button, choose, settle };
  }

  it('asks the same question and sends the choice', async () => {
    const rollDamage = vi.fn().mockReturnValue(new Promise(() => undefined));
    const { el, button, choose } = open(rollDamage);
    expect(plain(el.textContent)).toContain('Quem mais é atingido?');
    button().click();
    expect(rollDamage).not.toHaveBeenCalled();
    await choose('Toren');
    button().click();
    expect(JSON.stringify(rollDamage.mock.calls[0])).toContain('"targetId":"to"');
  });

  it("keeps the card's own look: an outlined roll and typing as a link", () => {
    const { el, button } = open();
    expect(button().classList).toContain('pick__main--quiet');
    expect(el.querySelector('button.type__back')?.textContent).toContain('Digitar o resultado');
  });

  it("names the second field with the spell's name, as the sheet does", async () => {
    const { el, button, choose, settle } = open(vi.fn(), {
      ...(pending as object),
      actionNamePt: 'Lâmina de Brasa com Adaga',
      parts: [
        { key: 'fury', labelPt: 'Fúria', auto: true },
        { key: 'weapon', labelPt: 'Lâmina de Brasa com Adaga' },
      ],
    } as never);
    await choose('Toren');
    button('Digitar o resultado').click();
    await settle();
    const labels = Array.from(el.querySelectorAll('.type__label'), (l) => plain(l.textContent));
    expect(labels.at(-1)).toBe('Lâmina de Brasa em Toren: 1d8');
  });

  it('says the general sentence, not that the combat is gone, when the list cannot be read', async () => {
    const lost = new ConnectError('not found', Code.NotFound);
    const { el, button, choose, settle } = open(
      vi.fn().mockRejectedValue(lost),
      pending,
      vi.fn().mockRejectedValue(new Error('offline')),
    );
    await choose('Toren');
    button().click();
    await settle();
    await settle();
    expect(plain(el.textContent)).toContain(GENERIC_FAILURE);
    expect(plain(el.textContent)).not.toContain('Esse combate não existe mais');
  });

  it('does not cut a spell\'s whole name at " com "', async () => {
    const { el, button, choose, settle } = open(vi.fn(), {
      ...(pending as object),
      actionNamePt: 'Golpe com Chamas',
    } as never);
    await choose('Toren');
    button('Digitar o resultado').click();
    await settle();
    const labels = Array.from(el.querySelectorAll('.type__label'), (l) => plain(l.textContent));
    expect(labels.at(-1)).toBe('Golpe com Chamas em Toren: 1d8');
  });
  it('sends the typed parts and the second creature, its sum in the last field', async () => {
    const rollDamage = vi.fn().mockReturnValue(new Promise(() => undefined));
    const { el, button, choose, settle } = open(rollDamage, {
      ...(pending as object),
      actionNamePt: 'Lâmina de Brasa com Adaga',
      diceCount: 2,
      parts: [
        {
          key: 'weapon',
          labelPt: 'Lâmina de Brasa com Adaga',
          diceCount: 1,
          diceSides: 4,
          flat: 3,
          damageTypeKey: 'damage-type:piercing',
          damageTypePt: 'perfurante',
        },
        {
          key: 'cantrip',
          labelPt: 'Lâmina de Brasa',
          diceCount: 1,
          diceSides: 8,
          damageTypeKey: 'damage-type:fire',
          damageTypePt: 'fogo',
        },
      ],
    } as never);
    await choose('Toren');
    button('Digitar o resultado').click();
    await settle();
    const fields = el.querySelectorAll<HTMLInputElement>('app-multi-roll input');
    expect(fields).toHaveLength(3);
    for (const [i, sum] of ['3', '6', '4'].entries()) {
      fields[i].value = sum;
      fields[i].dispatchEvent(new Event('input'));
    }
    await settle();
    el.querySelector('app-multi-roll form')!.dispatchEvent(new Event('submit'));
    await settle();
    expect(rollDamage).toHaveBeenCalledWith(
      'camp',
      expect.any(String),
      'p1',
      { parts: true },
      expect.any(String),
      {
        typedParts: [
          { damageType: 'damage-type:piercing', sum: 3 },
          { damageType: 'damage-type:fire', sum: 6 },
        ],
      },
      { targetId: 'to', sum: 4 },
    );
  });
});
