import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  MasterRule,
  type MasterRuleBreak,
  MasterRuleBreakSchema,
  MasterRuleWarningSchema,
} from '../../../gen/meurpg/play/v1/rule_warning_pb';

/** The refusal the server gives a master's call that breaks `rules`: for specs. */
export function warningError(
  rules: readonly MasterRule[],
  breaks: readonly Partial<Omit<MasterRuleBreak, '$typeName' | '$unknown'>>[] = [],
): ConnectError {
  return new ConnectError('rule', Code.FailedPrecondition, undefined, [
    {
      desc: MasterRuleWarningSchema,
      value: create(MasterRuleWarningSchema, {
        rules: [...rules],
        breaks: breaks.map((b) => create(MasterRuleBreakSchema, b)),
      }),
    },
  ]);
}
