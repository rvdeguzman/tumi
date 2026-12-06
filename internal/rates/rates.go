// Package rates fetches currency prices and caches them on disk.
package rates

import (
	"context"
	"time"

	"tumi/internal/calc"
)

// MaxAge is how old cached rates may get before Cached reports them stale.
const MaxAge = 12 * time.Hour

// Cached returns rates from the disk cache (zero Rates when none) and whether they are
// missing or older than MaxAge. It never touches the network.
func Cached() (r calc.Rates, stale bool) {
	panic("rates: Cached not implemented")
}

// Refresh fetches fiat and crypto prices, writes the cache, and returns the merged rates.
// When one source fails, its prices come from the existing cache; it errors only when no
// fresh price was fetched at all.
func Refresh(ctx context.Context) (calc.Rates, error) {
	panic("rates: Refresh not implemented")
}
