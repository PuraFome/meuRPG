import { TestBed } from '@angular/core/testing';
import { FormBuilder } from '@angular/forms';

import { createAttackGroup } from './basic-form';
import { NpcAttackCard } from './npc-attack-card';

describe('NpcAttackCard', () => {
  async function card(rangeM: string, longRangeM: string) {
    const group = createAttackGroup(TestBed.inject(FormBuilder), {
      name: 'Arco',
      attackBonus: 4,
      damageType: 'piercing',
    });
    group.patchValue({ rangeM, longRangeM });
    const fixture = TestBed.createComponent(NpcAttackCard);
    fixture.componentRef.setInput('group', group);
    fixture.componentRef.setInput('number', 1);
    await fixture.whenStable();
    const el = fixture.nativeElement as HTMLElement;
    return el.textContent!.replaceAll('\u00a0', ' ').replace(/\s+/g, ' ');
  }

  const line = 'Na ficha: Arco, +4 para acertar, 1d6 de dano perfurante';

  it('says by the empty field that the attack is a melee one of 1,5 m', async () => {
    const text = await card('', '');

    expect(text).toContain('Vazio: corpo a corpo de 1,5 m.');
    expect(text).toContain(line);
    expect(text).not.toContain(`${line},`);
  });

  it.each([
    ['3', '', 'corpo a corpo, 3 m'],
    ['18', '', 'alcance 18 m'],
    ['45', '180', 'alcance 45 m; até 180 m com desvantagem'],
  ])('says a range of %j and %j on the sheet line', async (rangeM, longRangeM, said) => {
    expect(await card(rangeM, longRangeM)).toContain(`${line}, ${said}`);
  });

  it.each([
    ['200', ''],
    ['2', ''],
    ['', '18'],
    ['18', '9'],
  ])('draws no sheet line while %j and %j are refused', async (rangeM, longRangeM) => {
    expect(await card(rangeM, longRangeM)).not.toContain('Na ficha:');
  });

  it('says the feet under each distance', async () => {
    const text = await card('45', '180');

    expect(text).toContain('150 pés.');
    expect(text).toContain('600 pés: até lá, com desvantagem.');
  });
});
