import { create } from '@bufbuild/protobuf';

import { MasterRule, MasterRuleWarningSchema } from '../../../gen/meurpg/play/v1/rule_warning_pb';
import { ruleRows } from './rule-warning';

const words = (t: string) => t.replace(/\u00a0/g, ' ');
const warning = create(MasterRuleWarningSchema, {
  rules: [MasterRule.REACH],
  breaks: [{ rule: MasterRule.REACH, targetId: 'g1', missingFt: 0 }],
});
const target = () => ({ name: 'Goblin' });

describe('the warning of a target beyond the range without a map (nm-05 state 9)', () => {
  it('says from where the range ends, never "0 m"', () => {
    const [row] = ruleRows(warning, { subtitle: 'x', target, beyondFt: () => 600 });
    expect(words(row.lines[0].right)).toBe('mais de 180 m');
    const [unknown] = ruleRows(warning, { subtitle: 'x', target });
    expect(unknown.lines[0].right).toBe('');
  });
});
