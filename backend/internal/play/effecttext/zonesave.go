package effecttext

// ZoneSave says what the saving throw of a spell's zone asks, without a number: the ability's name, what a failure does
// (falls prone, retches, is held) or the type of the damage.
func ZoneSave(ability string, prone, retch, restrain bool, damage string) string {
	ask := "Teste de resistência de " + ability + ". Se falhar, você "
	switch {
	case prone:
		return ask + "cai no chão."
	case retch:
		return ask + "passa a ação deste turno enjoado e cambaleando."
	case restrain:
		return ask + "fica contido até se soltar."
	}
	return ask + "sofre dano de " + damage + ". Se passar, metade do dano."
}
