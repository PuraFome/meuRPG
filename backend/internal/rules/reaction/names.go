package reaction

// Names are the Portuguese names of the reactions, as names_pt.json has them
// (play's TestReactionNamesAreTheOfficialOnes keeps them equal).
var Names = map[Kind]string{
	Shield:              "Escudo Arcano",
	UncannyDodgeKind:    "Esquiva Sobrenatural",
	HellishRebukeKind:   "Repreensão Infernal",
	CounterspellKind:    "Contramágica",
	CuttingWords:        "Palavras de Interrupção",
	DeflectKind:         "Defletir Projéteis",
	ManeuverReduceKind:  "Manobra",
	ProtectionKind:      "Estilo de Luta: Proteção",
	FeatherFall:         "Queda Suave",
	SlowFall:            "Queda Lenta",
	Concentration:       "Teste de concentração",
	MountSave:           "Teste para ficar na montaria",
	Dismount:            "Desmontar de pé",
	MasterCheck:         "Verificação do mestre",
	LegendaryResistance: "Resistência Lendária",
	ParryKind:           "Aparar",
	Readied:             "Ação preparada",
	Feature:             "Característica",
}

// NameKeys are the content keys of the reaction names.
var NameKeys = map[Kind]string{
	Shield:            "spell:shield",
	UncannyDodgeKind:  "feature:uncanny-dodge",
	HellishRebukeKind: "spell:hellish-rebuke",
	CounterspellKind:  "spell:counterspell",
	CuttingWords:      "feature:cutting-words",
	DeflectKind:       "feature:deflect-missiles",
	FeatherFall:       "spell:feather-fall",
	SlowFall:          "feature:slow-fall",
	ProtectionKind:    "feature:fighter-fighting-style-protection",
}
