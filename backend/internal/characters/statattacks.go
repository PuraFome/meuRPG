package characters

import "github.com/PuraFome/meuRPG/backend/internal/rules"

// neverFit are the attacks of a stat block that a basic sheet never held.
func neverFit(content *rules.Content, creature rules.Derived) []rules.Attack { return nil }
