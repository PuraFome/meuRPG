import { Code, ConnectError } from '@connectrpc/connect';

import { CoverSource } from '../../../gen/meurpg/play/v1/combat_pb';
import {
  MasterRule,
  type MasterRuleBreak,
  type MasterRuleWarning,
  MasterRuleWarningSchema,
} from '../../../gen/meurpg/play/v1/rule_warning_pb';
import { ActionKey } from '../connect/idempotency';
import { metersText } from '../units';
import { MASTER_RULE_TEXT } from './combat-errors';
import { sourceWord } from './cover';

/** The warning in a refused call of the master's, or `null` (another code, another detail). Never read from the message. */
export function ruleWarningOf(err: unknown): MasterRuleWarning | null {
  const connectErr = ConnectError.from(err, Code.Unavailable);
  if (connectErr.code !== Code.FailedPrecondition) {
    return null;
  }
  return connectErr.findDetails(MasterRuleWarningSchema)[0] ?? null;
}

/** What a call answers when the master read the warning and chose "Cancelar": not an error, nothing was written. */
export const RULE_CANCELLED = Symbol('rule-cancelled');
export type RuleCancelled = typeof RULE_CANCELLED;

/** A call that can be sent past rules: the rules the master confirmed, and the idempotency key of this request. */
export type WarnedSend<T> = (confirmedRules: MasterRule[], key: string) => Promise<T>;

const confirmedKeys = new ActionKey();

/**
 * Sends the call; on the warning asks, and on a yes sends the same call again with the rules the warning listed. A request
 * with rules is another request, so it has its own key, which stays for a retry of the same rules (a lost answer). A new
 * warning for the second call asks again with its list; a yes is for one call. Any other error is thrown as it came.
 */
export async function sendPastRules<T>(
  key: string,
  send: WarnedSend<T>,
  ask: (warning: MasterRuleWarning) => Promise<boolean>,
): Promise<T | RuleCancelled> {
  let confirmed: MasterRule[] = [];
  let sendKey = key;
  for (;;) {
    try {
      const result = await send(confirmed, sendKey);
      confirmedKeys.renew();
      return result;
    } catch (err) {
      const warning = ruleWarningOf(err);
      if (!warning) {
        throw err;
      }
      if (!(await ask(warning))) {
        return RULE_CANCELLED;
      }
      confirmed = [...warning.rules];
      sendKey = confirmedKeys.keyFor([key, confirmed]);
    }
  }
}

/** What the caller knows about a target that the warning does not carry. */
export interface RuleTarget {
  readonly name?: string;
  readonly coverSource?: CoverSource;
  /** "Grande". */
  readonly size?: string;
}

/** Who and what the warning is about, and what only the screen that called holds. */
export interface RuleSubject {
  /** "Brisa · Perdição". */
  readonly subtitle: string;
  /** The character the master acts for; left out for a creature of the master's. */
  readonly actingFor?: string;
  readonly target?: (targetId: string) => RuleTarget | undefined;
  /** How many targets or rays were picked (the count's line). */
  readonly picked?: number;
}

/** One rule of the warning, as the dialog draws it: a part of the turn's shape or an icon, the sentence and its lines. */
export interface RuleRow {
  readonly rule: MasterRule;
  readonly text: string;
  readonly economy?: 'action' | 'bonus' | 'reaction';
  readonly icon?: string;
  readonly lines: readonly { readonly left: string; readonly right: string }[];
}

const ICON: ReadonlyMap<MasterRule, string> = new Map([
  [MasterRule.SPELL_RANGE, 'straighten'],
  [MasterRule.REACH, 'straighten'],
  [MasterRule.ACTION_RANGE, 'straighten'],
  [MasterRule.TOTAL_COVER, 'shield'],
  [MasterRule.ATTACKS_USED, 'swords'],
  [MasterRule.BONUS_ACTION_SPELL_LIMIT, 'auto_awesome'],
  [MasterRule.GRAPPLE_SIZE, 'open_in_full'],
  [MasterRule.TARGET_COUNT, 'groups'],
]);

const ECONOMY: ReadonlyMap<MasterRule, 'action' | 'bonus' | 'reaction'> = new Map([
  [MasterRule.ACTION_USED, 'action'],
  [MasterRule.BONUS_ACTION_USED, 'bonus'],
  [MasterRule.REACTION_USED, 'reaction'],
]);

function breakLine(b: MasterRuleBreak, subject: RuleSubject): RuleRow['lines'][number] | null {
  const target = b.targetId ? subject.target?.(b.targetId) : undefined;
  const name = target?.name ?? '';
  // The three range rules are the ones drawn with the ruler.
  if (ICON.get(b.rule) === 'straighten') {
    return { left: name, right: `faltam ${metersText(b.missingFt)}` };
  }
  switch (b.rule) {
    case MasterRule.TOTAL_COVER:
      return { left: name, right: sourceWord(target?.coverSource ?? CoverSource.UNSPECIFIED) };
    case MasterRule.GRAPPLE_SIZE:
      return { left: name, right: target?.size ?? '' };
    case MasterRule.TARGET_COUNT:
      return {
        left: subject.picked === undefined ? '' : `${subject.picked} escolhidos`,
        right: `no máximo ${b.limit}`,
      };
    default:
      return null;
  }
}

/** The warning's rules in its order, the breaks of one rule under it. */
export function ruleRows(warning: MasterRuleWarning, subject: RuleSubject): RuleRow[] {
  return warning.rules.map((rule) => ({
    rule,
    text: MASTER_RULE_TEXT.get(rule) ?? 'Uma regra do jogo',
    economy: ECONOMY.get(rule),
    icon: ICON.get(rule),
    lines: warning.breaks
      .filter((b) => b.rule === rule)
      .map((b) => breakLine(b, subject))
      .filter((line) => line !== null)
      .filter((line) => line.left || line.right),
  }));
}
