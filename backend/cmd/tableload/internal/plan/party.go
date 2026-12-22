package plan

// party is the six SRD characters, one class each: three that fight with
// weapons and three that cast. The spells stop at the second circle, so every
// level from 3 to 5 takes them.
func party() []Character {
	return []Character{
		{
			Name: "Brasa", RaceKey: "race:human", ClassKey: "class:fighter", SubclassKey: "subclass:champion",
			ArmorKey: "equipment:chain-mail", Shield: true, Scores: Scores{Str: 16, Dex: 13, Con: 15, Int: 10, Wis: 12, Cha: 8},
			Skills: []string{"skill:athletics", "skill:perception"}, Weapons: []string{"equipment:longsword", "equipment:longbow"},
		},
		{
			Name: "Pensa", RaceKey: "race:gnome", SubraceKey: "subrace:rock-gnome", ClassKey: "class:wizard", SubclassKey: "subclass:evocation",
			Scores: Scores{Str: 8, Dex: 14, Con: 14, Int: 16, Wis: 12, Cha: 10},
			Skills: []string{"skill:arcana", "skill:history"}, Weapons: []string{"equipment:dagger"},
			Cantrips: []string{"spell:fire-bolt", "spell:ray-of-frost", "spell:light"},
			Spells:   []string{"spell:magic-missile", "spell:burning-hands", "spell:shield", "spell:scorching-ray"},
		},
		{
			Name: "Vela", RaceKey: "race:dwarf", SubraceKey: "subrace:hill-dwarf", ClassKey: "class:cleric", SubclassKey: "subclass:life",
			ArmorKey: "equipment:chain-mail", Shield: true, Scores: Scores{Str: 14, Dex: 10, Con: 14, Int: 8, Wis: 16, Cha: 12},
			Skills: []string{"skill:medicine", "skill:religion"}, Weapons: []string{"equipment:warhammer"},
			Cantrips: []string{"spell:sacred-flame", "spell:guidance", "spell:light"},
			Spells:   []string{"spell:bless", "spell:cure-wounds", "spell:healing-word", "spell:guiding-bolt"},
		},
		{
			Name: "Sombra", RaceKey: "race:halfling", SubraceKey: "subrace:lightfoot-halfling", ClassKey: "class:rogue", SubclassKey: "subclass:thief",
			ArmorKey: "equipment:leather-armor", Scores: Scores{Str: 8, Dex: 16, Con: 14, Int: 12, Wis: 12, Cha: 13},
			Skills: []string{"skill:stealth", "skill:sleight-of-hand", "skill:perception", "skill:deception"}, Weapons: []string{"equipment:shortsword", "equipment:shortbow"},
		},
		{
			Name: "Chama", RaceKey: "race:tiefling", ClassKey: "class:sorcerer", SubclassKey: "subclass:draconic",
			Scores: Scores{Str: 8, Dex: 14, Con: 14, Int: 12, Wis: 10, Cha: 16},
			Skills: []string{"skill:arcana", "skill:persuasion"}, Weapons: []string{"equipment:dagger"},
			Cantrips: []string{"spell:fire-bolt", "spell:ray-of-frost", "spell:light", "spell:prestidigitation"},
			Spells:   []string{"spell:magic-missile", "spell:burning-hands", "spell:shield", "spell:scorching-ray"},
		},
		{
			Name: "Rocha", RaceKey: "race:half-orc", ClassKey: "class:barbarian", SubclassKey: "subclass:berserker",
			Scores: Scores{Str: 16, Dex: 14, Con: 15, Int: 8, Wis: 12, Cha: 10},
			Skills: []string{"skill:athletics", "skill:survival"}, Weapons: []string{"equipment:greataxe", "equipment:handaxe"},
		},
	}
}
