package vision

// Obscurity is what the light on a viewer's own square does to a Perception check that relies on sight.
type Obscurity uint8

// The obscurities.
const (
	ObscurityNone Obscurity = iota
)

// OwnObscurity is a stub until the tests are seen red.
func (l *Lit) OwnObscurity(Viewer) Obscurity { return ObscurityNone }

// The dim and dark obscurities.
const (
	ObscurityDim  Obscurity = 1
	ObscurityDark Obscurity = 2
)
