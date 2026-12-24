import type { ManeuverDieOption } from '../../../../../gen/meurpg/play/v1/combat_pb';

/** The weapon-attack table dice by key, with the uses left, for the offer. */
export function usesByKey(options: readonly ManeuverDieOption[]) {
  return Object.fromEntries(
    options.flatMap((o) =>
      o.die
        ? [
            [
              o.die.key,
              { resource: o.die.resource, left: o.usesLeft, resourceNamePt: o.resourceNamePt },
            ],
          ]
        : [],
    ),
  );
}
