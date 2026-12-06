package scenariotest

import (
	"errors"
	"fmt"
)

// PlayMap is the grid of a combat and its layers.
type PlayMap struct {
	Columns   int          `json:"columns"`
	Rows      int          `json:"rows"`
	Difficult [][2]int     `json:"difficult"`
	Walls     [][2]int     `json:"walls"`
	NoPass    [][2]int     `json:"no_pass"`
	Cover     []MapCover   `json:"cover"`
	Surface   []MapSurface `json:"surface"`
	Doors     []MapDoor    `json:"doors"`
	Light     *MapLight    `json:"light"`
	Lights    []MapLamp    `json:"lights"`
	Fog       *MapFog      `json:"fog"`
	Sunlight  *MapSunlight `json:"sunlight"`
}

// MapCover is the cover of a square: half or three_quarters.
type MapCover struct {
	At     [2]int `json:"at"`
	Degree string `json:"degree"`
}

// MapSurface is the surface of a square: water or climbable.
type MapSurface struct {
	At   [2]int `json:"at"`
	Kind string `json:"kind"`
}

// MapDoor is a door on a square.
type MapDoor struct {
	At    [2]int `json:"at"`
	State string `json:"state"`
}

// MapLight is the light of the map: a base level and the squares that differ from it.
type MapLight struct {
	Base    string           `json:"base"`
	Squares []MapLightSquare `json:"squares"`
}

// MapLightSquare is the light level of a painted square.
type MapLightSquare struct {
	At    [2]int `json:"at"`
	Level string `json:"level"`
}

// MapLamp is a light source: the radius of its bright light and how much further its dim light goes.
type MapLamp struct {
	At       [2]int `json:"at"`
	BrightFt int    `json:"bright_ft"`
	DimFt    int    `json:"dim_ft"`
}

// MapFog switches the fog on.
type MapFog struct {
	On          bool `json:"on"`
	GroupVision bool `json:"group_vision"`
}

// MapSunlight is sunlight over the whole map or over squares.
type MapSunlight struct {
	Scope   string   `json:"scope"`
	Squares [][2]int `json:"squares"`
}

var (
	coverDegrees = []string{"half", "three_quarters"}
	surfaceKinds = []string{"water", "climbable"}
	doorStates   = []string{"open", "closed", "locked", "barred", "secret"}
	lightLevels  = []string{"dark", "dim", "bright"}
)

func (m PlayMap) inGrid(what string, sq [2]int) error {
	if sq[0] < 0 || sq[0] >= m.Columns || sq[1] < 0 || sq[1] >= m.Rows {
		return fmt.Errorf("%s %v is outside the %d by %d grid", what, sq, m.Columns, m.Rows)
	}
	return nil
}

func (m PlayMap) squares(what string, list [][2]int) error {
	var err error
	for _, sq := range list {
		err = errors.Join(err, m.inGrid(what, sq))
	}
	return err
}

func (m PlayMap) validate() error {
	err := errors.Join(inRange("columns", m.Columns, 4, 200), inRange("rows", m.Rows, 1, 400))
	if err != nil {
		return err
	}
	return errors.Join(m.checkTerrain(), m.checkLight(), m.checkSun())
}

func (m PlayMap) checkTerrain() error {
	err := errors.Join(m.squares("difficult", m.Difficult), m.squares("walls", m.Walls), m.squares("no_pass", m.NoPass))
	for _, c := range m.Cover {
		err = errors.Join(err, m.inGrid("cover", c.At), oneOf("cover degree", c.Degree, coverDegrees))
	}
	for _, s := range m.Surface {
		err = errors.Join(err, m.inGrid("surface", s.At), oneOf("surface kind", s.Kind, surfaceKinds))
	}
	for _, d := range m.Doors {
		err = errors.Join(err, m.inGrid("door", d.At), oneOf("door state", d.State, doorStates))
	}
	return err
}

func (m PlayMap) checkLight() error {
	var err error
	if m.Light != nil {
		if m.Light.Base != "" {
			err = oneOf("light base", m.Light.Base, lightLevels)
		}
		for _, s := range m.Light.Squares {
			err = errors.Join(err, m.inGrid("light", s.At), oneOf("light level", s.Level, lightLevels))
		}
	}
	for _, l := range m.Lights {
		err = errors.Join(err, m.inGrid("lights", l.At), checkLamp(l))
	}
	return err
}

func checkLamp(l MapLamp) error {
	err := errors.Join(inRange("bright_ft", l.BrightFt, 0, 120), inRange("dim_ft", l.DimFt, 0, 120))
	if l.BrightFt%5 != 0 || l.DimFt%5 != 0 {
		err = errors.Join(err, errors.New("a light radius is a multiple of 5 ft"))
	}
	if l.BrightFt == 0 && l.DimFt == 0 {
		err = errors.Join(err, errors.New("a light source has a radius"))
	}
	return err
}

func (m PlayMap) checkSun() error {
	if m.Sunlight == nil {
		return nil
	}
	err := oneOf("sunlight scope", m.Sunlight.Scope, []string{"map", "squares"})
	if m.Sunlight.Scope == "squares" && len(m.Sunlight.Squares) == 0 {
		err = errors.Join(err, errors.New("sunlight of squares names squares"))
	}
	if m.Sunlight.Scope == "map" && len(m.Sunlight.Squares) > 0 {
		err = errors.Join(err, errors.New("sunlight of the map names no squares"))
	}
	return errors.Join(err, m.squares("sunlight", m.Sunlight.Squares))
}
