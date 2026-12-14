import type { CombatViewItemsDirective } from './combat-view-items';

/**
 * What the combat view's children use of it: the view's own signals, computeds and flow holders (the very same
 * instances) and the actions they trigger. It is the type of `childReads`, so a new entry is one line there.
 */
export type CombatViewReads = CombatViewItemsDirective['childReads'];
