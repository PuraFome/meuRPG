package play

// armorClass is the armor class a reaction's event kept, 0 for none.
func (r *reactionEvent) armorClass() int32 {
	if r == nil {
		return 0
	}
	return r.AC
}

// raiseArmorClass puts on the line of a hit Escudo stopped the armor class it was compared with then, which the
// master alone reads. An event that kept none leaves the line's own.
func (e *logEntry) raiseArmorClass(pending string, ac int32) {
	if ac == 0 {
		return
	}
	if e.ev.Pending == pending {
		e.ev.TargetAC = ac
	}
	for i := range e.ev.Hits {
		if e.ev.Hits[i].Pending == pending {
			e.ev.Hits[i].TargetAC = ac
		}
	}
}
