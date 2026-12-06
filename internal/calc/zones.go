package calc

import (
	"strings"
	"time"
	_ "time/tzdata" // zone lookups must not depend on the host's zoneinfo
)

// zoneAbbrevs match exactly (uppercase) so they do not collide with units like pt or ct.
var zoneAbbrevs = map[string]string{
	"UTC": "UTC", "GMT": "GMT",
	"EST": "America/New_York", "EDT": "America/New_York", "ET": "America/New_York",
	"CST": "America/Chicago", "CDT": "America/Chicago", "CT": "America/Chicago",
	"MST": "America/Denver", "MDT": "America/Denver", "MT": "America/Denver",
	"PST": "America/Los_Angeles", "PDT": "America/Los_Angeles", "PT": "America/Los_Angeles",
	"AKST": "America/Anchorage", "AKDT": "America/Anchorage",
	"HST": "Pacific/Honolulu",
	"CET": "Europe/Berlin", "CEST": "Europe/Berlin",
	"BST": "Europe/London",
	"WET": "Europe/Lisbon", "WEST": "Europe/Lisbon",
	"EET": "Europe/Athens", "EEST": "Europe/Athens",
	"MSK":  "Europe/Moscow",
	"IST":  "Asia/Kolkata",
	"JST":  "Asia/Tokyo",
	"KST":  "Asia/Seoul",
	"HKT":  "Asia/Hong_Kong",
	"SGT":  "Asia/Singapore",
	"AEST": "Australia/Sydney", "AEDT": "Australia/Sydney",
	"NZST": "Pacific/Auckland", "NZDT": "Pacific/Auckland",
}

// zoneCities match case-insensitively; multi-word names are merged by the lexer.
var zoneCities = map[string]string{
	"utc": "UTC", "gmt": "GMT",
	"new york": "America/New_York", "nyc": "America/New_York", "boston": "America/New_York",
	"washington": "America/New_York", "miami": "America/New_York", "atlanta": "America/New_York",
	"toronto": "America/Toronto", "montreal": "America/Toronto",
	"chicago": "America/Chicago", "dallas": "America/Chicago", "houston": "America/Chicago",
	"denver": "America/Denver", "phoenix": "America/Phoenix",
	"los angeles": "America/Los_Angeles", "san francisco": "America/Los_Angeles",
	"seattle": "America/Los_Angeles", "las vegas": "America/Los_Angeles", "vancouver": "America/Vancouver",
	"anchorage": "America/Anchorage", "honolulu": "Pacific/Honolulu",
	"mexico city": "America/Mexico_City", "bogota": "America/Bogota", "lima": "America/Lima",
	"caracas": "America/Caracas", "santiago": "America/Santiago", "buenos aires": "America/Argentina/Buenos_Aires",
	"sao paulo": "America/Sao_Paulo", "rio de janeiro": "America/Sao_Paulo",
	"london": "Europe/London", "dublin": "Europe/Dublin", "lisbon": "Europe/Lisbon",
	"paris": "Europe/Paris", "berlin": "Europe/Berlin", "madrid": "Europe/Madrid", "rome": "Europe/Rome",
	"amsterdam": "Europe/Amsterdam", "brussels": "Europe/Brussels", "vienna": "Europe/Vienna",
	"zurich": "Europe/Zurich", "geneva": "Europe/Zurich", "stockholm": "Europe/Stockholm",
	"oslo": "Europe/Oslo", "copenhagen": "Europe/Copenhagen", "helsinki": "Europe/Helsinki",
	"prague": "Europe/Prague", "warsaw": "Europe/Warsaw", "budapest": "Europe/Budapest",
	"athens": "Europe/Athens", "istanbul": "Europe/Istanbul", "moscow": "Europe/Moscow",
	"kyiv": "Europe/Kyiv", "kiev": "Europe/Kyiv",
	"cairo": "Africa/Cairo", "lagos": "Africa/Lagos", "nairobi": "Africa/Nairobi",
	"johannesburg": "Africa/Johannesburg", "cape town": "Africa/Johannesburg",
	"tel aviv": "Asia/Jerusalem", "jerusalem": "Asia/Jerusalem", "riyadh": "Asia/Riyadh",
	"dubai": "Asia/Dubai", "tehran": "Asia/Tehran", "karachi": "Asia/Karachi",
	"mumbai": "Asia/Kolkata", "delhi": "Asia/Kolkata", "new delhi": "Asia/Kolkata",
	"kolkata": "Asia/Kolkata", "bangalore": "Asia/Kolkata", "dhaka": "Asia/Dhaka",
	"bangkok": "Asia/Bangkok", "jakarta": "Asia/Jakarta", "singapore": "Asia/Singapore",
	"kuala lumpur": "Asia/Kuala_Lumpur", "manila": "Asia/Manila", "hong kong": "Asia/Hong_Kong",
	"shanghai": "Asia/Shanghai", "beijing": "Asia/Shanghai", "taipei": "Asia/Taipei",
	"seoul": "Asia/Seoul", "tokyo": "Asia/Tokyo", "osaka": "Asia/Tokyo",
	"sydney": "Australia/Sydney", "melbourne": "Australia/Melbourne", "brisbane": "Australia/Brisbane",
	"perth": "Australia/Perth", "auckland": "Pacific/Auckland",
}

// zonePhrases lists the multi-word city names for the lexer to merge.
func zonePhrases() []string {
	var out []string
	for s := range zoneCities {
		if strings.Contains(s, " ") {
			out = append(out, s)
		}
	}
	return out
}

// zoneLocs holds every zone the tables name, loaded once so lookups need no lock.
var zoneLocs = loadZones()

func loadZones() map[string]*time.Location {
	locs := map[string]*time.Location{}
	for _, table := range []map[string]string{zoneAbbrevs, zoneCities} {
		for _, name := range table {
			if _, done := locs[name]; done {
				continue
			}
			loc, err := time.LoadLocation(name)
			if err != nil {
				panic(err) // tzdata is embedded, so only a misspelled table entry fails
			}
			locs[name] = loc
		}
	}
	return locs
}

// lookupZone resolves a timezone abbreviation or city word.
func lookupZone(t *token) (*time.Location, bool) {
	name, ok := zoneAbbrevs[t.text]
	if !ok {
		name, ok = zoneCities[t.low]
	}
	if !ok {
		return nil, false
	}
	return zoneLocs[name], true
}
