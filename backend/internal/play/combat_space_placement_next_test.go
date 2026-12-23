package play

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// next is the square for one more creature of one square.
func (p *placement) next() (grid.Square, bool) { return p.Next(1) }
