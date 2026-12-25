import { Injectable, signal } from '@angular/core';

/**
 * Whether the combat on the screen is on a map with no fog, where the light does not count: the combat view writes it, the roll
 * mode picker reads it to tell the master. `false` without a map, on a map with fog and outside a combat.
 */
@Injectable({ providedIn: 'root' })
export class CombatFog {
  readonly off = signal(false);
}
