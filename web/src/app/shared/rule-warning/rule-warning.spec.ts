import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';
import { Code, ConnectError } from '@connectrpc/connect';
import { of } from 'rxjs';

import { CoverSource } from '../../../gen/meurpg/play/v1/combat_pb';
import { MasterRule } from '../../../gen/meurpg/play/v1/rule_warning_pb';
import { combatErrorMessage, MASTER_RULE_TEXT } from '../../core/combat/combat-errors';
import { ruleRows, ruleWarningOf, RULE_CANCELLED } from '../../core/combat/rule-warning';
import { describeConnectError } from '../../core/connect/connect-errors';
import { MasterWarning } from './master-warning';
import { openRuleWarning, ruleWarningData } from './rule-warning-sheet';
import { warningError } from './rule-warning-testing';
import { nextTurn } from '../../../test-settle';

function dialogText(): string {
  return document.querySelector('app-rule-warning-sheet')?.textContent ?? '';
}

function button(name: string): HTMLButtonElement {
  return Array.from(
    document.querySelectorAll<HTMLButtonElement>('app-rule-warning-sheet button'),
  ).find((b) => b.textContent?.trim() === name)!;
}

const spell = warningError(
  [MasterRule.SPELL_RANGE, MasterRule.TOTAL_COVER],
  [
    { rule: MasterRule.SPELL_RANGE, targetId: 'a', missingFt: 15 },
    { rule: MasterRule.SPELL_RANGE, targetId: 'b', missingFt: 5 },
    { rule: MasterRule.TOTAL_COVER, targetId: 'a' },
  ],
);
const subject = {
  subtitle: 'Mira · Bane',
  actingFor: 'Mira',
  target: (id: string) => ({ name: id === 'a' ? 'Ogre' : 'Goblin', coverSource: CoverSource.MAP }),
};

describe('the master warning', () => {
  afterEach(() => TestBed.inject(MatDialog).closeAll());

  it('has a sentence for every rule', () => {
    const rules = Object.values(MasterRule).filter((r) => typeof r === 'number' && r !== 0);
    expect(rules).toHaveLength(11);
    for (const rule of rules) {
      expect(MASTER_RULE_TEXT.get(rule as MasterRule)).toBeTruthy();
    }
  });

  it('reads the typed detail only', () => {
    expect(ruleWarningOf(spell)?.rules).toHaveLength(2);
    expect(ruleWarningOf(new ConnectError('x', Code.FailedPrecondition))).toBeNull();
  });

  it('counts rules, puts the breaks of one rule together and says who sees the log', () => {
    const data = ruleWarningData(ruleWarningOf(spell)!, subject, false);
    expect(data.title).toBe('Isso quebra 2 regras');
    expect(data.quiet).toBe(
      'Se você seguir, o registro guarda as regras. Só você e o dono de Mira veem.',
    );
    expect(data.rows.map((r) => r.lines.length)).toEqual([2, 1]);
    expect(data.rows[1].lines[0]).toEqual({ left: 'Ogre', right: 'do mapa' });
    const one = ruleRows(
      ruleWarningOf(
        warningError([MasterRule.TARGET_COUNT], [{ rule: MasterRule.TARGET_COUNT, limit: 3 }]),
      )!,
      { subtitle: '', picked: 4 },
    );
    expect(one[0].lines).toEqual([{ left: '4 escolhidos', right: 'no máximo 3' }]);
  });

  it('draws an alert dialog with the list, the focus on "Cancelar", and Esc answering no', async () => {
    const dialog = TestBed.inject(MatDialog);
    const answers: unknown[] = [];
    openRuleWarning(dialog, ruleWarningOf(spell)!, subject).subscribe((a) => answers.push(a));
    await nextTurn();
    const container = document.querySelector('[role="alertdialog"]')!;
    expect(container.getAttribute('aria-labelledby')).toBe('rule-warning-t');
    expect(container.getAttribute('aria-describedby')).toBe('rule-warning-list');
    expect(dialogText()).toContain('Fora do alcance da magia');
    expect(document.activeElement).toBe(button('Cancelar'));
    button('Cancelar').dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
    );
    await nextTurn();
    expect(answers).toEqual([false]);
  });

  describe('the shared catch', () => {
    const answer = (yes: boolean) =>
      vi
        .spyOn(TestBed.inject(MatDialog), 'open')
        .mockReturnValue({ afterClosed: () => of(yes) } as never);

    it('sends once when nothing is broken', async () => {
      const open = answer(true);
      const send = vi.fn().mockResolvedValue('ok');
      await expect(TestBed.inject(MasterWarning).send(() => subject, 'k', send)).resolves.toBe(
        'ok',
      );
      expect(send).toHaveBeenCalledExactlyOnceWith(undefined, 'k');
      expect(open).not.toHaveBeenCalled();
    });

    it('on a yes sends the listed rules with another key, and asks again for a new list', async () => {
      const open = answer(true);
      const send = vi
        .fn()
        .mockRejectedValueOnce(warningError([MasterRule.REACH]))
        .mockRejectedValueOnce(warningError([MasterRule.REACH, MasterRule.ACTION_USED]))
        .mockResolvedValue('ok');
      await expect(TestBed.inject(MasterWarning).send(() => subject, 'k', send)).resolves.toBe(
        'ok',
      );
      expect(open).toHaveBeenCalledTimes(2);
      expect(send.mock.calls.map((c) => c[0])).toEqual([
        undefined,
        [MasterRule.REACH],
        [MasterRule.REACH, MasterRule.ACTION_USED],
      ]);
      expect(new Set(send.mock.calls.map((c) => c[1])).size).toBe(3);
    });

    it('keeps the key of a confirmed request for its retry', async () => {
      answer(true);
      const keys: string[] = [];
      const send = async (rules: MasterRule[] | undefined, key: string) => {
        if (!rules) {
          throw warningError([MasterRule.REACH]);
        }
        keys.push(key);
        throw new ConnectError('lost', Code.Unavailable);
      };
      const warning = TestBed.inject(MasterWarning);
      await expect(warning.send(() => subject, 'k', send)).rejects.toThrow();
      await expect(warning.send(() => subject, 'k', send)).rejects.toThrow();
      expect(keys[0]).toBe(keys[1]);
    });

    it('on "Cancelar" answers cancelled and sends nothing more', async () => {
      answer(false);
      const send = vi.fn().mockRejectedValue(warningError([MasterRule.REACH]));
      await expect(TestBed.inject(MasterWarning).send(() => subject, 'k', send)).resolves.toBe(
        RULE_CANCELLED,
      );
      expect(send).toHaveBeenCalledTimes(1);
    });

    it('lets another refusal through', async () => {
      const open = answer(true);
      const refusal = new ConnectError('no', Code.PermissionDenied);
      await expect(
        TestBed.inject(MasterWarning).send(
          () => subject,
          'k',
          () => Promise.reject(refusal),
        ),
      ).rejects.toBe(refusal);
      expect(open).not.toHaveBeenCalled();
    });
  });

  // A tab older than the server does not know the detail: it reads the shared Portuguese fallback (C3).
  it('reads the shared sentence for a refusal whose detail it does not know', () => {
    const unknown = new ConnectError('x', Code.FailedPrecondition);
    const fallback = 'Não foi possível falar com o servidor agora. Tente de novo em instantes.';
    expect(combatErrorMessage(unknown, 'conjurar a magia')).toBe(fallback);
    expect(describeConnectError(unknown, {})).toBe(fallback);
  });
});
