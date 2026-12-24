import {
  type Combatant,
  type Encounter,
  type SpellZone,
  SpellZoneVisibility,
  WallSide,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { joinDots, upFirst } from '../format/text';
import { abilityName } from '../effects/ability-choice';
import { metersText } from '../units';
import { shapeText } from './area-text';
import type { Square } from './combat-grid';
import { isPlayer } from './combat-view';
import { isTheatre } from './theatre';
import {
  type MemberToken,
  type ZoneMembersSource,
  cardWords,
  catchesLine,
  memberToken,
} from './zone-members';
import { SPHERE_SPELL_KEY } from './sphere-spell';
import { zoneMoveCost } from './zone-move';

/**
 * What the combat screen says about a spell zone (RN-37): the pure view of `Encounter.zones`, tested without a DOM.
 * The client never infers or fills what the server left out: a zone with `detailsHidden` reads name, area, caster,
 * concentration and occupants, even if a field slipped through, and a zone the server did not send is not drawn.
 */

/** Who reads the zones: the master sees every zone; a player's combatants decide the occupants they may name. */
export interface ZoneViewer {
  readonly master: boolean;
  readonly combatants: readonly Combatant[];
  /** The combat has no map (RN-25): a zone without squares reads who is listed in it. */
  readonly theatre?: boolean;
}

/** A name on a chip of a zone's card; the master's carries the eye for a hidden combatant. */
export interface ZoneName {
  readonly id: string;
  readonly label: string;
  readonly hidden: boolean;
}

export interface ZoneNameGroup {
  /** "Aqui", "Perto". */
  readonly prefix: string;
  readonly names: readonly ZoneName[];
}

/** A zone of a combat without a map: the card shows its caster's token, when the app asks and who is listed. */
export interface ZoneNoMap {
  readonly caster: MemberToken;
  /** "Pega quem entra e quem começa o turno ali."; empty for a reader the server tells no moment. */
  readonly when: string;
  readonly groups: readonly ZoneNameGroup[];
  /** "Ninguém na área."; empty when somebody is listed. */
  readonly empty: string;
  /** The master's button: "Quem está na área". */
  readonly button: string;
  /** What the master's edit reads. */
  readonly source: ZoneMembersSource;
}

const LETTERS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ';

/** The letter of the zone at `index` of the list: A to Z, then A2, B2 and so on. */
export function zoneLetter(index: number): string {
  const letter = LETTERS[index % LETTERS.length];
  return index < LETTERS.length ? letter : `${letter}${Math.floor(index / LETTERS.length) + 1}`;
}

export interface ZoneView {
  readonly id: string;
  /** The zone's letter: on the map's corner badge, in the legend and in the list. The burning side of a wall takes the wall's. */
  readonly letter: string;
  readonly spellKey: string;
  /** "Raio Lunar": the spell alone, for the map's legend. */
  readonly spellName: string;
  /** "Raio Lunar · Bartolo". */
  readonly label: string;
  /** The pieces of the detail line, in the order the board reads them. */
  readonly pieces: readonly string[];
  /** The pieces joined with a middle dot. */
  readonly detail: string;
  /** "restam 9 rodadas", "restam 59 min"; empty with no count (or hidden). */
  readonly roundsLeft: string;
  /** "Concentração de Bartolo"; empty for a spell that does not need it. */
  readonly concentration: string;
  /** "Aqui: Tor, Jabuti"; empty with nobody the viewer may name. */
  readonly occupants: string;
  /** "Só você vê" for a zone of a hidden caster, else empty. */
  readonly masterOnly: string;
  /** The master's calls for this spell (RN-37), one line each; none for a player or a spell with none. */
  readonly calls: readonly string[];
  /** "Pega quem termina o turno a até 1,5 m dela.": when the app asks, without a map or for the sphere; else empty. */
  readonly when: string;
  /** "Perto: Goblin 2, Bento": who the viewer sees near the sphere on a map; empty without a map and for any other zone. */
  readonly near: string;
  /** "No seu turno, mova com a ação, até 18 m.": the caster's player's alone, on any turn. */
  readonly moveHint: string;
  /** The map draws the outline dashed (the zone of a hidden caster). */
  readonly dashed: boolean;
  readonly detailsHidden: boolean;
  readonly canMove: boolean;
  readonly canEnd: boolean;
  readonly origin: Square | null;
  readonly squares: readonly Square[];
  /** The squares near the sphere the viewer may read; empty for a zone that asks only who is in it. */
  readonly nearSquares: readonly Square[];
  /** The squares of a wall's burning side the viewer may read; empty for a zone that is no wall. */
  readonly burningSquares: readonly Square[];
  /** The side of the wall that burns; UNSPECIFIED for a zone that is no wall. */
  readonly wallSide: WallSide;
  /** Set for a zone of a combat without a map, whose card has no letter and no swatch; else `null`. */
  readonly noMap: ZoneNoMap | null;
}

/** The sphere sheds bright light this far, and dim light as far again (SRD 5.1). */
const SPHERE_LIGHT_FT = 20;

/** The master's calls the spells leave to the table: one line each, for the master's card only. */
export const CALL_WORDS: Readonly<Record<string, string>> = {
  master_light:
    'Você decide: a luz de uma magia de nível 2 ou menor que toque a Escuridão é dissipada.',
  master_wind: 'Você decide: um vento forte dispersa a Névoa em 1 rodada.',
  master_breath: 'Você decide: quem não precisa respirar passa no teste sem rolar.',
  master_ignites: 'Você decide: objetos inflamáveis que ninguém veste nem carrega pegam fogo.',
  master_sphere_light: `Você decide a luz: clara até ${metersText(SPHERE_LIGHT_FT)} dela, penumbra por mais ${metersText(SPHERE_LIGHT_FT)}.`,
  master_moonlight:
    'Você decide: um metamorfo faz o teste com desvantagem e, se falhar, volta à forma original e não muda de forma até sair da luz; o cilindro fica em penumbra.',
  master_webs:
    'Você decide: cada 1,5 m de teia exposto ao fogo queima em 1 rodada (2d4 de fogo a quem começa o turno nele), e a teia sem apoio desaba no início do próximo turno de quem conjurou.',
};

const NOTE_WORDS: Readonly<Record<string, string>> = {
  restrains: 'impedido; para se soltar, uma ação e um teste de Força contra a CD da magia',
  difficult_terrain: 'terreno difícil',
  speed_halved: 'velocidade pela metade',
};

/** A round is 6 seconds, so ten rounds are a minute: under ten the zone counts rounds, from ten minutes. */
export function roundsLeftText(rounds: number): string {
  if (rounds <= 0) {
    return '';
  }
  if (rounds === 1) {
    return 'resta 1 rodada';
  }
  return rounds < 10 ? `restam ${rounds} rodadas` : `restam ${Math.floor(rounds / 10)} min`;
}

/** "Cilindro de 1,5 m de raio": the shape of the area in words (the same phrase as the area picker's). */
function shapeWords(zone: SpellZone): string {
  // The sphere is 1.5 m wide, not 1.5 m in radius.
  if (zone.spellKey === SPHERE_SPELL_KEY) {
    return `Esfera de ${metersText(zone.sizeFt)}`;
  }
  return upFirst(shapeText({ shape: zone.shape, sizeFt: zone.sizeFt, widthFt: 0 }));
}

function shapeAndMove(zone: SpellZone): string {
  const shape = shapeWords(zone);
  return zone.movesPerTurnFt > 0
    ? `${shape}, anda ${metersText(zone.movesPerTurnFt)} por turno`
    : shape;
}

function saveText(zone: SpellZone): string {
  if (zone.saveAbility === '') {
    return '';
  }
  const name = abilityName(zone.saveAbility, zone.saveAbilityNamePt);
  return zone.saveDc === undefined ? name : `${name} CD ${zone.saveDc}`;
}

function damageText(zone: SpellZone): string {
  if (zone.damageDice === '') {
    return '';
  }
  const base = zone.damageTypeNamePt
    ? `${zone.damageDice} ${zone.damageTypeNamePt}`
    : zone.damageDice;
  if (zone.saveAbility === '') {
    return `${base}, sem teste`;
  }
  return zone.halfOnSave ? `${base}, metade se passar` : base;
}

function pieces(zone: SpellZone): string[] {
  if (zone.detailsHidden) {
    return [shapeWords(zone)];
  }
  const notes = zone.notes.flatMap((n) => NOTE_WORDS[n] ?? []);
  return [shapeAndMove(zone), saveText(zone), damageText(zone), ...notes].filter((p) => p !== '');
}

/** "Aqui: Bento, Corvo": the listed creatures the viewer may name; empty with none. */
function listedText(prefix: string, ids: readonly string[], viewer: ZoneViewer): string {
  const names = ids.flatMap((id) => {
    const c = viewer.combatants.find((x) => x.id === id);
    return c && (viewer.master || !c.hidden) ? [c.label] : [];
  });
  return names.length > 0 ? `${prefix}: ${names.join(', ')}` : '';
}

/** Where the caster's player moves it: the server sends the range to that player and to the master alone. */
function moveHint(zone: SpellZone, viewer: ZoneViewer): string {
  const cost = zoneMoveCost(zone);
  if (viewer.master || zone.detailsHidden || zone.moveRangeFt <= 0 || !cost) {
    return '';
  }
  const word = cost === 'bonus' ? 'a ação bônus' : 'a ação';
  return `No seu turno, mova com ${word}, até ${metersText(zone.moveRangeFt)}.`;
}

function namesOf(ids: readonly string[], viewer: ZoneViewer): ZoneName[] {
  return viewer.combatants.flatMap((c) =>
    ids.includes(c.id) && (viewer.master || !c.hidden)
      ? [{ id: c.id, label: c.label, hidden: viewer.master && c.hidden }]
      : [],
  );
}

function noMapView(zone: SpellZone, viewer: ZoneViewer): ZoneNoMap {
  const owner = viewer.combatants.find((c) => c.id === zone.ownerCombatantId);
  const word = cardWords(zone.spellKey);
  const groups = [
    { prefix: word.here, names: namesOf(zone.occupantIds, viewer) },
    { prefix: word.nearHere, names: namesOf(zone.nearIds ?? [], viewer) },
  ].filter((g) => g.names.length > 0);
  return {
    caster: memberToken(owner, zone.ownerLabel),
    when: catchesLine(zone.catches ?? [], zone.spellKey),
    groups,
    empty: groups.length > 0 ? '' : word.nobody,
    button: word.button,
    source: {
      zoneId: zone.id,
      spellKey: zone.spellKey,
      spellName: zone.spellNamePt,
      ownerId: zone.ownerCombatantId,
      ownerLabel: zone.ownerLabel,
      ownerPlayer: !!owner && isPlayer(owner),
      sizeFt: zone.sizeFt,
      damageDice: zone.damageDice,
      saveAbility: zone.saveAbility,
      restrains: zone.notes.includes('restrains'),
      inside: zone.occupantIds,
      near: zone.nearIds ?? [],
      spared: zone.sparedIds ?? [],
      caught: zone.caughtIds ?? [],
      catches: zone.catches ?? [],
    },
  };
}

/** Who the card names in or near the zone, and when the app asks. */
function whoAndWhen(
  zone: SpellZone,
  viewer: ZoneViewer,
  noMap: ZoneNoMap | null,
): Pick<ZoneView, 'occupants' | 'near' | 'when'> {
  const word = cardWords(zone.spellKey);
  // Nobody is in the sphere: its card on a map reads who is near it.
  if (!noMap && zone.spellKey === SPHERE_SPELL_KEY) {
    return {
      occupants: '',
      near: listedText(word.nearHere, zone.nearIds ?? [], viewer),
      when: zone.detailsHidden ? '' : catchesLine(['turn_end'], zone.spellKey),
    };
  }
  return {
    occupants: listedText(word.here, zone.occupantIds, viewer),
    near: '',
    when: noMap?.when ?? '',
  };
}

/** The view of a zone for `viewer`. */
export function zoneView(zone: SpellZone, viewer: ZoneViewer, index = 0): ZoneView {
  const parts = pieces(zone);
  const masterOnly = zone.visibility === SpellZoneVisibility.MASTER_ONLY;
  const noMap = viewer.theatre && zone.squares.length === 0 ? noMapView(zone, viewer) : null;
  return {
    id: zone.id,
    letter: noMap ? '' : zoneLetter(index),
    spellKey: zone.spellKey,
    spellName: zone.spellNamePt,
    label: joinDots([zone.spellNamePt, zone.ownerLabel]),
    pieces: parts,
    detail: joinDots(parts),
    roundsLeft: zone.detailsHidden ? '' : roundsLeftText(zone.roundsLeft),
    concentration: zone.concentration ? `Concentração de ${zone.ownerLabel}` : '',
    ...whoAndWhen(zone, viewer, noMap),
    masterOnly: masterOnly ? 'Só você vê' : '',
    calls:
      viewer.master && !zone.detailsHidden ? zone.notes.flatMap((n) => CALL_WORDS[n] ?? []) : [],
    moveHint: moveHint(zone, viewer),
    dashed: masterOnly,
    detailsHidden: zone.detailsHidden,
    // The card's "Mover" is the master's free one; the caster's player moves from the row of the turn (RN-37).
    canMove: viewer.master && zoneMoveCost(zone) !== null,
    canEnd: viewer.master,
    origin: zone.origin ? { col: zone.origin.col, row: zone.origin.row } : null,
    squares: zone.squares.map((s) => ({ col: s.col, row: s.row })),
    nearSquares: (zone.nearSquares ?? []).map((s) => ({ col: s.col, row: s.row })),
    burningSquares: zone.burningSquares.map((s) => ({ col: s.col, row: s.row })),
    wallSide: zone.wallSide,
    noMap,
  };
}

/** The zones of the combat on screen for `master` or a player, in the order the server sent (the order they were cast). */
export function zoneViews(encounter: Encounter | null, master: boolean): ZoneView[] {
  if (!encounter) {
    return [];
  }
  const viewer: ZoneViewer = {
    master,
    combatants: encounter.combatants,
    theatre: isTheatre(encounter),
  };
  return encounter.zones.map((z, i) => zoneView(z, viewer, i));
}
