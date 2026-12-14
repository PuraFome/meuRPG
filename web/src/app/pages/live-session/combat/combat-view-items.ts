import { afterNextRender, computed, Directive, effect, untracked } from '@angular/core';

import { turnBlockOf } from '../../../core/characters/consumables';
import { focusWithRing } from '../../../core/creatures/focus-ring';
import { ChargesClient } from '../../../core/play/charges-client';
import { openUseConsumable } from '../../../shared/consumable-use/use-consumable-sheet';
import { tabId } from '../../../shared/tab-list/tab-list';
import { CombatItems } from './combat-items';
import { CombatViewPartsDirective } from './combat-view-parts';
import type { CombatViewReads } from './combat-view-reads';

/** The combat's "Itens" tab: the potions and scrolls of the character on turn and the "Usar" sheet. */
@Directive()
export abstract class CombatViewItemsDirective extends CombatViewPartsDirective {
  /** The potions and scrolls of the character on turn: the "Itens" tab and the "Usar" sheet of the combat (`CombatItems`). */
  protected readonly items = new CombatItems({
    client: () => this.injector.get(ChargesClient),
    campaignId: () => this.campaignId(),
    // The own combatant: the player's character, or the one the master acts for.
    characterId: () => this.own()?.characterId ?? '',
    name: () => this.own()?.label ?? '',
    byMaster: () => this.isMaster(),
    enabled: () => this.myTurn() && !this.ownDown(),
    signature: () => {
      const o = this.own();
      return o ? `${this.encounter()?.currentCombatantId}|${o.actionUsed}` : '';
    },
    // The Action of the turn is spent (the row sits folded under "Ação · Usada"), or the turn is not the character's: the sheet says so.
    turnBlock: () =>
      turnBlockOf({ myTurn: this.myTurn(), actionUsed: this.own()?.actionUsed ?? false }),
    dice: () => Promise.resolve({ mode: this.diceMode(), preference: this.dicePreference() }),
    openUse: (data) => openUseConsumable(this.dialog, this.bottomSheet, data),
    // The row of the potion is folded or gone once the Action is spent: the tab takes the focus then.
    focusItem: (key) =>
      afterNextRender(
        () => {
          const root = this.host.nativeElement;
          focusWithRing(
            root.querySelector<HTMLElement>(`[data-item-row="${key}"] .row__btn`) ??
              root.querySelector<HTMLElement>(`#${tabId('acts', 'items')}`),
          );
        },
        { injector: this.injector },
      ),
  });

  /** What the children read of the view, the very same instances: one object, so an OnPush child sees the same input until the view is gone. */
  protected readonly childReads: CombatViewReads = {
    campaignId: this.campaignId,
    state: this.state,
    diceMode: this.diceMode,
    dicePreference: this.dicePreference,
    info: this.info,
    adjustable: this.adjustable,
    formTimes: this.formTimes,
    busy: this.busy,
    deathsHidden: this.deathsHidden,
    theatre: this.theatre,
    wideLayout: this.wideLayout,
    laptop: this.laptop,
    coverRequest: this.coverRequest,
    coverAgainst: this.coverAgainst,
    turnLabel: this.turnLabel,
    turnSide: this.turnSide,
    options: this.options,
    reactionStopped: this.reactionStopped,
    rechargeRolls: this.rechargeRolls,
    npcCardOn: this.npcCardOn,
    image: this.image,
    mapName: this.mapName,
    layers: this.layers,
    offerMarks: this.offerMarks,
    acting: this.acting,
    sunPainting: this.sunPainting,
    unplaced: this.unplaced,
    creatureTab: this.creatureTab,
    creatureLocked: this.creatureLocked,
    creaturePending: (id) => this.creaturePending(id),
    creatureTrapNotes: this.creatureTrapNotes,
    myTurn: this.myTurn,
    own: this.own,
    ownDown: this.ownDown,
    cuttingWindow: this.cuttingWindow,
    attacksLeft: this.attacksLeft,
    attacksPerAction: this.attacksPerAction,
    ownSlots: this.ownSlots,
    spellDetails: this.spellDetails,
    actionNote: this.actionNote,
    ownPendingRoll: this.ownPendingRoll,
    waiting: this.waiting,
    familiar: this.familiar,
    wild: this.wild,
    ownVitals: this.ownVitals,
    stay: this.stay,
    contestAttacks: this.contestAttacks,
    contestFacts: this.contestFacts,
    beastBlock: this.beastBlock,
    offRail: this.offRail,
    offReaction: this.offReaction,
    sheets: this.sheets,
    deaths: this.deaths,
    offers: this.offers,
    rage: this.rage,
    moves: this.moves,
    targeting: this.targeting,
    sunFlow: this.sunFlow,
    log: this.log,
    legendary: this.legendary,
    creatureOptions: this.creatureOptions,
    gearFlow: this.gearFlow,
    items: this.items,
    contest: this.contest,
    actCard: this.actCard,
    actCardTitle: this.actCardTitle,
    actCardHitPoints: this.actCardHitPoints,
    actFor: this.actFor,
    actingShapes: this.actingShapes,
    ownHitPoints: this.ownHitPoints,
    queueFirst: this.queueFirst,
    held: this.held,
    heldCanType: this.heldCanType,
    autoLeft: this.autoLeft,
    offerLeft: this.offerLeft,
    revealSpellNames: this.revealSpellNames,
    canUndoMove: this.canUndoMove,
    deathDue: this.deathDue,
    dying: this.dying,
    vitals: this.vitals,
    zoneFlow: this.zoneFlow,
    coverTargets: this.coverTargets,
    everyone: this.everyone,
    owed: this.owed,
    waitNote: this.waitNote,
    waitWhy: this.waitWhy,
    legendaryLeft: this.legendaryLeft,
    turnKey: this.turnKey,
    idleOnTurn: this.idleOnTurn,
    joint: this.joint,
    phone: this.phone,
    heldCanRoll: this.heldCanRoll,
    initiative: this.initiative,
    refreshed: this.refreshed,
    sessionNumber: this.sessionNumber,
    traps: this.traps,
    chat: this.chat,
    stickyTurn: this.stickyTurn,
    turnAlert: this.turnAlert,
    showTabs: this.showTabs,
    tabs: this.tabs,
    tab: this.tab,
    tabId: this.tabId,
    partAsking: this.partAsking,
    turn: this.turn,
    ownMaxHp: this.ownMaxHp,
    opportunities: this.opportunities,
    trapNote: this.trapNote,
    ownConcentration: this.ownConcentration,
    orderBelow: this.orderBelow,
    armorClass: this.armorClass,
    notices: this.notices,
    railOn: this.railOn,
    railTab: this.railTab,
    railTabItems: this.railTabItems,
    moveRowOn: this.moveRowOn,
    jointOthers: this.jointOthers,
    deathNote: this.deathNote,
    fogVision: this.fogVision,
  };

  private readonly turnOf = computed(() => this.encounter()?.currentCombatantId ?? '');

  constructor() {
    super();
    // What a use said is not carried into the next turn.
    effect(() => {
      this.turnOf();
      untracked(() => this.items.forgetNotice());
    });
  }
}
