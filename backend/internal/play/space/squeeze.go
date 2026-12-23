package space

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// Pack is the value a combatant's row keeps for the space s it squeezes into: what s does not hold, with its square and
// its side. 0 is a whole space. veiled marks a rider whose mount the master hides.
func Pack(s grid.Space, veiled bool) int64 { return 0 }

// Apply is s without what v leaves out, when v was worked out for the square and the side of s; else s as it is.
func Apply(s grid.Space, v int64) grid.Space { return s }

// Squeezed says whether v is of a squeezed space whose stored square is at.
func Squeezed(v int64, at grid.Square) bool { return false }

// Veiled says whether v is of a squeezed rider whose mount the master hides.
func Veiled(v int64) bool { return false }

// Stored is the value for a creature of the size standing on at (grid.Terrain.Stand).
func Stored(t grid.Terrain, size grid.Size, at grid.Square, veiled bool) int64 { return 0 }
