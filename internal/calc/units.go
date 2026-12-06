package calc

import (
	"math"
	"strings"
)

var (
	dLength    = Dim{dimLength: 1}
	dArea      = Dim{dimLength: 2}
	dVolume    = Dim{dimLength: 3}
	dMass      = Dim{dimMass: 1}
	dTime      = Dim{dimTime: 1}
	dTemp      = Dim{dimTemp: 1}
	dData      = Dim{dimData: 1}
	dMoney     = Dim{dimMoney: 1}
	dAngle     = Dim{dimAngle: 1}
	dSpeed     = Dim{dimLength: 1, dimTime: -1}
	dEnergy    = Dim{dimMass: 1, dimLength: 2, dimTime: -2}
	dPower     = Dim{dimMass: 1, dimLength: 2, dimTime: -3}
	dForce     = Dim{dimMass: 1, dimLength: 1, dimTime: -2}
	dPressure  = Dim{dimMass: 1, dimLength: -1, dimTime: -2}
	dFrequency = Dim{dimTime: -1}
)

const (
	inch   = 0.0254
	foot   = 12 * inch
	mile   = 5280 * foot
	gallon = 231 * inch * inch * inch
	day    = 86400.0
	year   = 365.2425 * day
	month  = year / 12
)

// unitDef is one row of the unit table.
type unitDef struct {
	sym    string // display symbol, also matched exactly
	dim    Dim
	factor float64     // base units per unit
	offset float64     // zero shift (°C, °F)
	syms   []string    // more case-sensitive spellings
	names  []string    // case-insensitive spellings
	expand []aliasTerm // definition of a compound unit, used to reduce mph·h to mi
}

func n(s ...string) []string { return s }

var unitDefs = []unitDef{
	// Length (metre)
	{sym: "m", dim: dLength, factor: 1, names: n("meter", "meters", "metre", "metres")},
	{sym: "km", dim: dLength, factor: 1e3, names: n("kilometer", "kilometers", "kilometre", "kilometres")},
	{sym: "cm", dim: dLength, factor: 1e-2, names: n("centimeter", "centimeters", "centimetre", "centimetres")},
	{sym: "mm", dim: dLength, factor: 1e-3, names: n("millimeter", "millimeters", "millimetre", "millimetres")},
	{sym: "µm", dim: dLength, factor: 1e-6, syms: n("um", "μm"), names: n("micrometer", "micrometers", "micron", "microns")},
	{sym: "nm", dim: dLength, factor: 1e-9, names: n("nanometer", "nanometers", "nanometre", "nanometres")},
	{sym: "mi", dim: dLength, factor: mile, names: n("mile", "miles")},
	{sym: "yd", dim: dLength, factor: 3 * foot, names: n("yard", "yards")},
	{sym: "ft", dim: dLength, factor: foot, syms: n("'"), names: n("foot", "feet")},
	{sym: "in", dim: dLength, factor: inch, syms: n(`"`), names: n("inch", "inches")},
	{sym: "nmi", dim: dLength, factor: 1852, names: n("nautical mile", "nautical miles")},
	{sym: "ly", dim: dLength, factor: 9.4607304725808e15, names: n("light year", "light years", "lightyear", "lightyears")},
	{sym: "au", dim: dLength, factor: 1.495978707e11, names: n("astronomical unit", "astronomical units")},
	{sym: "px", dim: dLength, factor: inch / 96, names: n("pixel", "pixels")},
	{sym: "pt", dim: dLength, factor: inch / 72},
	{sym: "em", dim: dLength, factor: 16 * inch / 96},
	{sym: "rem", dim: dLength, factor: 16 * inch / 96},

	// Area (m²)
	{sym: "acre", dim: dArea, factor: 4046.8564224, names: n("acre", "acres"), expand: []aliasTerm{{"ft", 2}}},
	{sym: "ha", dim: dArea, factor: 1e4, names: n("hectare", "hectares"), expand: []aliasTerm{{"m", 2}}},

	// Volume (m³)
	{sym: "L", dim: dVolume, factor: 1e-3, syms: n("l"), names: n("liter", "liters", "litre", "litres")},
	{sym: "ml", dim: dVolume, factor: 1e-6, syms: n("mL"), names: n("milliliter", "milliliters", "millilitre", "millilitres")},
	{sym: "cl", dim: dVolume, factor: 1e-5, syms: n("cL"), names: n("centiliter", "centiliters", "centilitre", "centilitres")},
	{sym: "dl", dim: dVolume, factor: 1e-4, syms: n("dL"), names: n("deciliter", "deciliters", "decilitre", "decilitres")},
	{sym: "gal", dim: dVolume, factor: gallon, names: n("gallon", "gallons")},
	{sym: "qt", dim: dVolume, factor: gallon / 4, names: n("quart", "quarts")},
	{sym: "pint", dim: dVolume, factor: gallon / 8, names: n("pint", "pints")},
	{sym: "cup", dim: dVolume, factor: gallon / 16, names: n("cup", "cups")},
	{sym: "fl oz", dim: dVolume, factor: gallon / 128, names: n("fl oz", "fluid ounce", "fluid ounces")},
	{sym: "tbsp", dim: dVolume, factor: gallon / 256, names: n("tablespoon", "tablespoons")},
	{sym: "tsp", dim: dVolume, factor: gallon / 768, names: n("teaspoon", "teaspoons")},

	// Mass (kilogram)
	{sym: "g", dim: dMass, factor: 1e-3, names: n("gram", "grams", "gramme", "grammes")},
	{sym: "kg", dim: dMass, factor: 1, names: n("kilogram", "kilograms", "kilo", "kilos")},
	{sym: "mg", dim: dMass, factor: 1e-6, names: n("milligram", "milligrams")},
	{sym: "µg", dim: dMass, factor: 1e-9, syms: n("ug", "μg"), names: n("microgram", "micrograms")},
	{sym: "t", dim: dMass, factor: 1e3, names: n("tonne", "tonnes", "metric ton", "metric tons")},
	{sym: "lb", dim: dMass, factor: 0.45359237, syms: n("lbs"), names: n("pound", "pounds")},
	{sym: "oz", dim: dMass, factor: 0.45359237 / 16, names: n("ounce", "ounces")},
	{sym: "st", dim: dMass, factor: 14 * 0.45359237, names: n("stone", "stones")},
	{sym: "ct", dim: dMass, factor: 2e-4, names: n("carat", "carats")},

	// Time (second)
	{sym: "ns", dim: dTime, factor: 1e-9, names: n("nanosecond", "nanoseconds")},
	{sym: "µs", dim: dTime, factor: 1e-6, syms: n("us", "μs"), names: n("microsecond", "microseconds")},
	{sym: "ms", dim: dTime, factor: 1e-3, names: n("millisecond", "milliseconds")},
	{sym: "s", dim: dTime, factor: 1, syms: n("sec", "secs"), names: n("second", "seconds")},
	{sym: "min", dim: dTime, factor: 60, syms: n("mins"), names: n("minute", "minutes")},
	{sym: "h", dim: dTime, factor: 3600, syms: n("hr", "hrs"), names: n("hour", "hours")},
	{sym: "d", dim: dTime, factor: day, names: n("day", "days")},
	{sym: "wk", dim: dTime, factor: 7 * day, syms: n("wks"), names: n("week", "weeks")},
	{sym: "mo", dim: dTime, factor: month, names: n("month", "months")},
	{sym: "yr", dim: dTime, factor: year, syms: n("yrs"), names: n("year", "years")},
	{sym: "decade", dim: dTime, factor: 10 * year, names: n("decade", "decades")},
	{sym: "century", dim: dTime, factor: 100 * year, names: n("century", "centuries")},

	// Temperature (kelvin)
	{sym: "°C", dim: dTemp, factor: 1, offset: 273.15, syms: n("C", "℃"), names: n("celsius")},
	{sym: "°F", dim: dTemp, factor: 5.0 / 9, offset: 459.67 * 5 / 9, syms: n("F", "℉"), names: n("fahrenheit")},
	{sym: "K", dim: dTemp, factor: 1, names: n("kelvin", "kelvins")},

	// Data (bit)
	{sym: "bit", dim: dData, factor: 1, syms: n("b"), names: n("bit", "bits")},
	{sym: "B", dim: dData, factor: 8, names: n("byte", "bytes")},
	{sym: "kB", dim: dData, factor: 8e3, syms: n("KB"), names: n("kilobyte", "kilobytes")},
	{sym: "MB", dim: dData, factor: 8e6, names: n("megabyte", "megabytes")},
	{sym: "GB", dim: dData, factor: 8e9, names: n("gigabyte", "gigabytes")},
	{sym: "TB", dim: dData, factor: 8e12, names: n("terabyte", "terabytes")},
	{sym: "PB", dim: dData, factor: 8e15, names: n("petabyte", "petabytes")},
	{sym: "KiB", dim: dData, factor: 8 << 10, names: n("kibibyte", "kibibytes")},
	{sym: "MiB", dim: dData, factor: 8 << 20, names: n("mebibyte", "mebibytes")},
	{sym: "GiB", dim: dData, factor: 8 << 30, names: n("gibibyte", "gibibytes")},
	{sym: "TiB", dim: dData, factor: 8 << 40, names: n("tebibyte", "tebibytes")},
	{sym: "kb", dim: dData, factor: 1e3, syms: n("Kb"), names: n("kilobit", "kilobits")},
	{sym: "Mb", dim: dData, factor: 1e6, names: n("megabit", "megabits")},
	{sym: "Gb", dim: dData, factor: 1e9, names: n("gigabit", "gigabits")},
	{sym: "Tb", dim: dData, factor: 1e12, names: n("terabit", "terabits")},

	// Angle (radian)
	{sym: "rad", dim: dAngle, factor: 1, names: n("radian", "radians")},
	{sym: "°", dim: dAngle, factor: math.Pi / 180, syms: n("deg"), names: n("degree", "degrees")},
	{sym: "turn", dim: dAngle, factor: 2 * math.Pi, names: n("turn", "turns")},
	{sym: "grad", dim: dAngle, factor: math.Pi / 200, names: n("gradian", "gradians")},

	// Speed (m/s)
	{sym: "mph", dim: dSpeed, factor: mile / 3600, expand: []aliasTerm{{"mi", 1}, {"h", -1}}},
	{sym: "kn", dim: dSpeed, factor: 1852.0 / 3600, syms: n("kt"), names: n("knot", "knots"), expand: []aliasTerm{{"nmi", 1}, {"h", -1}}},

	// Energy (joule)
	{sym: "J", dim: dEnergy, factor: 1, names: n("joule", "joules")},
	{sym: "kJ", dim: dEnergy, factor: 1e3, names: n("kilojoule", "kilojoules")},
	{sym: "MJ", dim: dEnergy, factor: 1e6, names: n("megajoule", "megajoules")},
	{sym: "cal", dim: dEnergy, factor: 4.184, names: n("calorie", "calories")},
	{sym: "kcal", dim: dEnergy, factor: 4184, names: n("kilocalorie", "kilocalories")},
	{sym: "Wh", dim: dEnergy, factor: 3600, names: n("watt hour", "watt hours"), expand: []aliasTerm{{"W", 1}, {"h", 1}}},
	{sym: "kWh", dim: dEnergy, factor: 3.6e6, names: n("kilowatt hour", "kilowatt hours"), expand: []aliasTerm{{"kW", 1}, {"h", 1}}},
	{sym: "eV", dim: dEnergy, factor: 1.602176634e-19, names: n("electronvolt", "electronvolts")},

	// Power (watt)
	{sym: "W", dim: dPower, factor: 1, names: n("watt", "watts")},
	{sym: "kW", dim: dPower, factor: 1e3, names: n("kilowatt", "kilowatts")},
	{sym: "MW", dim: dPower, factor: 1e6, names: n("megawatt", "megawatts")},
	{sym: "hp", dim: dPower, factor: 745.69987158227022, names: n("horsepower")},

	// Force (newton), pressure (pascal), frequency (hertz)
	{sym: "N", dim: dForce, factor: 1, names: n("newton", "newtons")},
	{sym: "Pa", dim: dPressure, factor: 1, names: n("pascal", "pascals")},
	{sym: "kPa", dim: dPressure, factor: 1e3, names: n("kilopascal", "kilopascals")},
	{sym: "bar", dim: dPressure, factor: 1e5, names: n("bar", "bars")},
	{sym: "atm", dim: dPressure, factor: 101325, names: n("atmosphere", "atmospheres")},
	{sym: "psi", dim: dPressure, factor: 6894.757293168361},
	{sym: "Hz", dim: dFrequency, factor: 1, names: n("hertz")},
	{sym: "kHz", dim: dFrequency, factor: 1e3, names: n("kilohertz")},
	{sym: "MHz", dim: dFrequency, factor: 1e6, names: n("megahertz")},
	{sym: "GHz", dim: dFrequency, factor: 1e9, names: n("gigahertz")},
}

// unitAlias names a power or product of table units: sq ft = ft², kph = km/h.
type unitAlias struct {
	names []string // case-insensitive
	terms []aliasTerm
}

type aliasTerm struct {
	sym string
	pow int
}

func sq(sym string, names ...string) unitAlias {
	return unitAlias{names, []aliasTerm{{sym, 2}}}
}

func cu(sym string, names ...string) unitAlias {
	return unitAlias{names, []aliasTerm{{sym, 3}}}
}

var unitAliases = []unitAlias{
	sq("m", "m2", "sq m", "square meter", "square meters", "square metre", "square metres"),
	sq("km", "km2", "sq km", "square kilometer", "square kilometers", "square kilometre", "square kilometres"),
	sq("cm", "cm2", "sq cm", "square centimeter", "square centimeters"),
	sq("mm", "mm2", "sq mm", "square millimeter", "square millimeters"),
	sq("ft", "ft2", "sq ft", "square foot", "square feet"),
	sq("in", "in2", "sq in", "square inch", "square inches"),
	sq("mi", "mi2", "sq mi", "square mile", "square miles"),
	sq("yd", "yd2", "sq yd", "square yard", "square yards"),
	cu("m", "m3", "cu m", "cubic meter", "cubic meters", "cubic metre", "cubic metres"),
	cu("cm", "cm3", "cc", "cu cm", "cubic centimeter", "cubic centimeters"),
	cu("ft", "ft3", "cu ft", "cubic foot", "cubic feet"),
	cu("in", "in3", "cu in", "cubic inch", "cubic inches"),
	{n("kph", "kmh"), []aliasTerm{{"km", 1}, {"h", -1}}},
}

// unitIndex holds the lookup maps built from unitDefs and unitAliases.
type unitIndex struct {
	exact map[string]Unit      // case-sensitive symbols
	lower map[string]Unit      // lowercased names
	fold  map[string]Unit      // lowercased symbols; nil when ambiguous (gb is GB or Gb)
	sym   map[string]*BaseUnit // display symbol → unit
}

var units = buildUnits()

func buildUnits() unitIndex {
	ix := unitIndex{exact: map[string]Unit{}, lower: map[string]Unit{}, fold: map[string]Unit{}, sym: map[string]*BaseUnit{}}
	for _, d := range unitDefs {
		b := &BaseUnit{Sym: d.sym, Dim: d.dim, Factor: d.factor, Offset: d.offset}
		u := Unit{{b, 1}}
		ix.sym[d.sym] = b
		for _, s := range append([]string{d.sym}, d.syms...) {
			ix.exact[s] = u
			k := strings.ToLower(s)
			if prev, seen := ix.fold[k]; seen && (prev == nil || prev[0].U != b) {
				ix.fold[k] = nil
			} else {
				ix.fold[k] = u
			}
		}
		for _, s := range d.names {
			ix.lower[s] = u
		}
	}
	for _, d := range unitDefs {
		if d.expand != nil {
			ix.sym[d.sym].Expand = ix.terms(d.expand)
		}
	}
	for _, a := range unitAliases {
		u := ix.terms(a.terms)
		for _, s := range a.names {
			ix.lower[s] = u
		}
	}
	return ix
}

func (ix unitIndex) terms(ts []aliasTerm) Unit {
	var u Unit
	for _, t := range ts {
		u = append(u, Term{ix.sym[t.sym], t.pow})
	}
	return u
}

// unitPhrases lists the multi-word unit names for the lexer to merge.
func unitPhrases() []string {
	var out []string
	add := func(names []string) {
		for _, s := range names {
			if strings.Contains(s, " ") {
				out = append(out, s)
			}
		}
	}
	for _, d := range unitDefs {
		add(d.names)
	}
	for _, a := range unitAliases {
		add(a.names)
	}
	return out
}

// calendarMonths lists the time units that add to dates by calendar months (AddDate)
// rather than by a fixed number of seconds.
var calendarMonths = map[string]int{"mo": 1, "yr": 12, "decade": 120, "century": 1200}
