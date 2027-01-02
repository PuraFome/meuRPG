import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { cannotAct, cannotActWhy, OWNER_ONLY_CONDITIONS } from './conditions';

/** The effects content: `TestTheOwnerOnlyConditionsAreTheOnesTheContentSays` keeps the server's list equal to it. */
const content = JSON.parse(
  readFileSync(
    resolve(process.cwd(), '../backend/internal/rules/srd51/effects/combat_effects.json'),
    'utf8',
  ),
) as { conditions: Record<string, { visibility: string }> };

describe('OWNER_ONLY_CONDITIONS', () => {
  it('is the conditions the effects content says only the owner reads', () => {
    const owner = Object.entries(content.conditions)
      .filter(([, c]) => c.visibility === 'owner')
      .map(([key]) => key);
    expect(owner.length).toBeGreaterThan(0);
    expect([...OWNER_ONLY_CONDITIONS].sort()).toEqual(owner.sort());
  });
});

describe('cannotActWhy', () => {
  it('names the condition that takes the actions', () => {
    expect(cannotActWhy({ conditions: ['condition:stunned'] })).toBe('Atordoado: não pode agir.');
    expect(cannotActWhy({ conditions: ['condition:poisoned', 'condition:paralyzed'] })).toBe(
      'Paralisado: não pode agir.',
    );
  });

  it('is empty for who can act', () => {
    expect(cannotActWhy({ conditions: ['condition:poisoned'] })).toBe('');
    expect(cannotActWhy({})).toBe('');
    expect(cannotAct({ conditions: ['condition:poisoned'] })).toBe(false);
  });
});
