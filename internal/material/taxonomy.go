package material

// Category names what kind of object a material is, so a client can present the
// catalog as a few coherent lists instead of one 47-row dropdown.
//
// The axis is *purpose*, not performance. A heavy velour curtain and a 50 mm
// mineral-wool panel absorb comparably at 1 kHz, but only one of them was
// manufactured to do it, and the question a user actually asks — "what can I add
// to treat this room?" — is answerable only if the answer is not filled up with
// furniture. Category is metadata about the object; it never enters the
// arithmetic.
type Category string

const (
	// CategoryStructural is the base construction and its finishes: concrete,
	// masonry, plasterboard, plaster, tile, timber floors, wall linings.
	CategoryStructural Category = "structural"

	// CategoryDoor is a door leaf.
	CategoryDoor Category = "door"

	// CategoryWindow is glazing.
	CategoryWindow Category = "window"

	// CategoryAperture is the absence of a leaf: a door or window standing
	// open, which is free space rather than a material and absorbs everything
	// that reaches it (ADR 0020). It is deliberately not `door` or `window`,
	// because those name what an opening is *filled with*, and this names the
	// case where it is filled with nothing. Keeping it separate is also what
	// stops it appearing in the type dropdowns: "open" is a state of an
	// opening, chosen with a slider, never a leaf a user picks.
	CategoryAperture Category = "aperture"

	// CategoryPhonoabsorbent is a purpose-made acoustic absorber: the mineral
	// wool, glass wool, foam, polyester, perforated, membrane, wood-wool and
	// acoustic-ceiling-tile families.
	CategoryPhonoabsorbent Category = "phonoabsorbent"

	// CategoryFurnishing is absorptive but not purpose-made — carpet, curtains,
	// seating, cork. It is what a room already contains rather than what a
	// treatment plan adds.
	CategoryFurnishing Category = "furnishing"
)

// categoryList is the admissible set, spelled out for the rejection message.
const categoryList = `"structural", "door", "window", "aperture", "phonoabsorbent" or "furnishing"`

// Valid reports whether c is one of the six defined categories.
//
// The zero value is not valid. A material with no category is invisible to every
// filter that uses one, and being invisible in a UI is a far quieter failure
// than being refused at decode time.
func (c Category) Valid() bool {
	switch c {
	case CategoryStructural, CategoryDoor, CategoryWindow, CategoryAperture, CategoryPhonoabsorbent, CategoryFurnishing:
		return true
	}
	return false
}

// AppliesTo names the surface classes a material may be assigned to.
//
// It is a permission, not a recommendation, and it deliberately has no
// multi-valued form: anything at home on more than one surface class is
// [AppliesToAll]. Pinning marble tile to the floor would block the wall tiling
// it is equally used for, and an enum able to distinguish "wall or ceiling" from
// "wall or floor" earns its complexity only once something needs to tell those
// two apart. So AppliesToAll reads as "not restricted to one surface class",
// not as "behaves identically on every surface".
//
// Doors and windows are [AppliesToWall]: an opening is cut out of a wall, and
// the DOOR and WINDOW surfaces carry area relocated from the wall containing
// them (see package geom's area-conservation invariant).
type AppliesTo string

const (
	AppliesToWall    AppliesTo = "wall"
	AppliesToFloor   AppliesTo = "floor"
	AppliesToCeiling AppliesTo = "ceiling"
	AppliesToAll     AppliesTo = "all"
)

// appliesToList is the admissible set, spelled out for the rejection message.
const appliesToList = `"wall", "floor", "ceiling" or "all"`

// Valid reports whether a is one of the four defined surface scopes. As with
// [Category.Valid], the zero value is not valid.
func (a AppliesTo) Valid() bool {
	switch a {
	case AppliesToWall, AppliesToFloor, AppliesToCeiling, AppliesToAll:
		return true
	}
	return false
}
