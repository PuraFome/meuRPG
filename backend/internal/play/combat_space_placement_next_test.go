package play

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// next is the square for one more creature of one square.
// The placement tests of one-square creatures (combat_move_test.go) call it.
func (p *placement) next() (grid.Square, bool) { return p.Next(1) }
