import { TestBed } from '@angular/core/testing';
import { FormBuilder } from '@angular/forms';

import { BasicCharacterFormValue } from '../character-editor.types';
import {
  basicFormToValue,
  createAttackGroup,
  createBasicForm,
  invalidBasicFields,
  parseDice,
  parseSigned,
  patchBasicForm,
} from './basic-form';

describe('parseSigned', () => {
  it.each([
    ['2', 2],
    ['+2', 2],
    ['-1', -1],
    ['−1', -1], // a real minus sign
    [' +4 ', 4],
    ['0', 0],
  ])('reads %j as %d', (text, n) => {
    expect(parseSigned(text)).toBe(n);
  });

  it.each(['', '+', '1,5', '2.5', 'dois', '1d6', '--1'])('refuses %j', (text) => {
    expect(parseSigned(text)).toBeNull();
  });
});

describe('parseDice', () => {
  it('reads NdS with the dice the rules allow', () => {
    expect(parseDice('1d6')).toEqual({ count: 1, sides: 6 });
    expect(parseDice(' 2D8 ')).toEqual({ count: 2, sides: 8 });
    expect(parseDice('20d12')).toEqual({ count: 20, sides: 12 });
  });

  it.each(['', 'd6', '0d6', '21d6', '1d7', '1d20', '1d6+2', '6'])('refuses %j', (text) => {
    expect(parseDice(text)).toBeNull();
  });
});

describe('the NPC short form', () => {
  const fb = () => TestBed.inject(FormBuilder);
  const goblin: BasicCharacterFormValue = {
    name: 'Goblin',
    hitPointsMax: 7,
    armorClass: 15,
    speedFt: 30,
    initiativeBonus: 2,
    attacks: [
      {
        name: 'Cimitarra',
        attackBonus: 4,
        damageDiceCount: 1,
        damageDiceSides: 6,
        damageBonus: 2,
        damageType: 'slashing',
        rangeFt: 0,
        longRangeFt: 0,
      },
      {
        name: 'Arco curto',
        attackBonus: 4,
        damageDiceCount: 2,
        damageDiceSides: 4,
        damageBonus: -1,
        damageType: 'piercing',
        rangeFt: 80,
        longRangeFt: 320,
      },
    ],
    legacyDamage: '',
    legacyAttackBonus: 0,
    description: 'Pequeno e esperto.',
    challengeRating: '1/4',
    xpValue: 50,
    portraitImageId: '',
    size: 4,
  };

  it('loads a sheet and gives the same value back (metres on screen, feet stored)', () => {
    const form = createBasicForm(fb());
    patchBasicForm(fb(), form, goblin);

    expect(form.controls.speedWalkM.value).toBe(9);
    expect(form.controls.initiativeBonus.value).toBe('+2');
    expect(form.controls.attacks.length).toBe(2);
    expect(form.valid).toBe(true);
    expect(basicFormToValue(form)).toEqual(goblin);
  });

  it('reads a sheet saved without a size as Médio, as the server does', () => {
    const form = createBasicForm(fb());
    patchBasicForm(fb(), form, { ...goblin, size: 0 });
    expect(form.controls.size.value).toBe(3);
    expect(basicFormToValue(form).size).toBe(3);
  });

  it('shows the range and the long range in metres, empty for none', () => {
    const form = createBasicForm(fb());
    patchBasicForm(fb(), form, goblin);
    const [sword, bow] = form.controls.attacks.controls;

    expect([sword.controls.rangeM.value, sword.controls.longRangeM.value]).toEqual(['', '']);
    expect([bow.controls.rangeM.value, bow.controls.longRangeM.value]).toEqual(['24', '96']);
  });

  it('gives back the same feet for every reach a sheet can hold', () => {
    for (let ft = 0; ft <= 600; ft++) {
      const attack = createAttackGroup(fb(), { name: 'A', damageType: 'fire', rangeFt: ft });
      const form = createBasicForm(fb());
      form.controls.attacks.push(attack);
      expect(basicFormToValue(form).attacks[0].rangeFt).toBe(ft);
    }
  });

  it('stores what is typed in metres as feet', () => {
    const form = createBasicForm(fb());
    form.controls.attacks.push(
      createAttackGroup(fb(), { name: 'Arco longo', damageType: 'piercing' }),
    );
    form.controls.attacks.at(0).patchValue({ rangeM: '45', longRangeM: '180' });

    expect(basicFormToValue(form).attacks[0]).toMatchObject({ rangeFt: 150, longRangeFt: 600 });
  });

  it.each([
    ['', '', null, null],
    ['1,5', '', null, null],
    ['3', '', null, null],
    ['45', '180', null, null],
    ['181', '', 'range', null],
    ['três', '', 'range', null],
    ['45', '181', null, 'range'],
    ['2', '', 'step', null],
    ['45', '46', null, 'step'],
    ['45', 'x', null, 'range'],
    ['', '18', null, 'normal'],
    ['1,5', '18', null, 'normal'],
    ['18', '9', null, 'short'],
  ])('checks a range of %j and a long range of %j', (rangeM, longRangeM, range, long) => {
    const attack = createAttackGroup(fb(), { name: 'A', damageType: 'fire' });
    // The long range first: it is checked again when the normal one changes.
    attack.controls.longRangeM.setValue(longRangeM);
    attack.controls.rangeM.setValue(rangeM);

    expect(Object.keys(attack.controls.rangeM.errors ?? {})).toEqual(range ? [range] : []);
    expect(Object.keys(attack.controls.longRangeM.errors ?? {})).toEqual(long ? [long] : []);
  });

  // A table creature's distance need not sit on a 1,5 m step (33 ft reads "9,9"): the sheet copied from it must
  // still save its other fields, with the same feet back (#1870).
  it('keeps a stored distance off the 1,5 m steps, and saves the same feet', () => {
    const form = createBasicForm(fb());
    patchBasicForm(fb(), form, {
      ...goblin,
      attacks: [{ ...goblin.attacks[0], rangeFt: 33, longRangeFt: 122 }],
    });
    form.controls.name.setValue('Goblin chefe');
    expect(form.valid).toBe(true);
    const [attack] = basicFormToValue(form).attacks;
    expect([attack.rangeFt, attack.longRangeFt]).toEqual([33, 122]);

    // A distance the master types still takes the steps.
    form.controls.attacks.at(0).controls.rangeM.setValue('10');
    expect(form.controls.attacks.at(0).controls.rangeM.errors).toEqual({ step: true });
  });

  it('names a refused distance with its attack', () => {
    const form = createBasicForm(fb());
    form.controls.name.setValue('Arqueiro');
    form.controls.attacks.push(createAttackGroup(fb(), { name: 'A', damageType: 'fire' }));
    form.controls.attacks.at(0).patchValue({ rangeM: '200', longRangeM: '9' });

    expect(invalidBasicFields(form).map((f) => f.label)).toEqual([
      'Ataque 1: Distância normal',
      'Ataque 1: Distância longa',
    ]);
  });

  it('keeps the old damage text for the note, and loading twice does not stack cards', () => {
    const old = { ...goblin, attacks: [], legacyDamage: 'mordida venenosa', legacyAttackBonus: 3 };
    const form = createBasicForm(fb());
    patchBasicForm(fb(), form, goblin);
    patchBasicForm(fb(), form, old);

    expect(form.controls.attacks.length).toBe(0);
    expect(basicFormToValue(form).legacyDamage).toBe('mordida venenosa');
    expect(basicFormToValue(form).legacyAttackBonus).toBe(3);
  });

  it('accepts speeds in steps of 1,5 m and refuses the rest', () => {
    const speed = createBasicForm(fb()).controls.speedWalkM;
    for (const ok of [0, 1.5, 4.5, 9, 90]) {
      speed.setValue(ok);
      expect(speed.valid).toBe(true);
    }
    for (const bad of [1, 2.2, -1.5, 91.5]) {
      speed.setValue(bad);
      expect(speed.valid).toBe(false);
    }
  });

  it('validates the initiative and the attack numbers within the API limits', () => {
    const form = createBasicForm(fb());
    form.controls.initiativeBonus.setValue('21');
    expect(form.controls.initiativeBonus.valid).toBe(false);
    form.controls.initiativeBonus.setValue('−10');
    expect(form.controls.initiativeBonus.valid).toBe(true);

    const attack = createAttackGroup(fb(), { name: 'Faca', damageType: 'piercing' });
    expect(attack.valid).toBe(true);
    attack.controls.attackBonus.setValue('+21');
    attack.controls.damageBonus.setValue('41');
    attack.controls.dice.setValue('1d20');
    expect(attack.controls.attackBonus.valid).toBe(false);
    expect(attack.controls.damageBonus.valid).toBe(false);
    expect(attack.controls.dice.valid).toBe(false);
  });

  it('allows at most three attacks', () => {
    const form = createBasicForm(fb());
    for (let i = 0; i < 4; i++) {
      form.controls.attacks.push(createAttackGroup(fb(), { name: 'A', damageType: 'fire' }));
    }
    expect(form.controls.attacks.valid).toBe(false);
    form.controls.attacks.removeAt(0);
    expect(form.controls.attacks.valid).toBe(true);
  });

  it('names the invalid fields, with the attack they belong to', () => {
    const form = createBasicForm(fb());
    form.controls.attacks.push(createAttackGroup(fb(), { name: 'A', damageType: 'fire' }));
    form.controls.attacks.push(createAttackGroup(fb())); // no name, no type
    form.controls.name.setValue('');

    expect(invalidBasicFields(form).map((f) => f.label)).toEqual([
      'Nome do personagem',
      'Ataque 2: Nome do ataque',
      'Ataque 2: Tipo de dano',
    ]);
  });
});
