// Package rates fetches currency prices and caches them on disk.
package rates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"tumi/internal/calc"
)

// MaxAge is how old cached rates may get before Cached reports them stale.
const MaxAge = 12 * time.Hour

// Source endpoints; variables so tests can point them at local servers.
var (
	fiatURL   = "https://open.er-api.com/v6/latest/USD"
	cryptoURL = "https://api.coingecko.com/api/v3/simple/price"
)

// coinIDs maps each crypto code to its CoinGecko id.
var coinIDs = map[string]string{
	"BTC": "bitcoin", "ETH": "ethereum", "SOL": "solana", "BNB": "binancecoin", "XRP": "ripple",
	"ADA": "cardano", "DOGE": "dogecoin", "LTC": "litecoin", "DOT": "polkadot", "USDT": "tether",
	"USDC": "usd-coin", "TRX": "tron", "AVAX": "avalanche-2", "LINK": "chainlink", "XMR": "monero",
}

// cacheFile is the on-disk shape of the rates cache.
type cacheFile struct {
	Updated time.Time          `json:"updated"`
	USDPer  map[string]float64 `json:"usd_per"`
}

// Cached returns rates from the disk cache (zero Rates when none) and whether they are
// missing or older than MaxAge. It never touches the network.
func Cached() (r calc.Rates, stale bool) {
	r, err := load()
	if err != nil {
		return calc.Rates{}, true
	}
	return r, time.Since(r.Updated) > MaxAge
}

// Refresh fetches fiat and crypto prices, writes the cache, and returns the merged rates.
// When one source fails, its prices come from the existing cache and Updated keeps the
// cache's time, so the rates stay as stale as their oldest prices and the failed source is
// retried; it errors only when no fresh price was fetched at all.
func Refresh(ctx context.Context) (calc.Rates, error) {
	var (
		wg                 sync.WaitGroup
		fiat, crypto       map[string]float64
		fiatErr, cryptoErr error
	)
	wg.Add(2)
	go func() { defer wg.Done(); fiat, fiatErr = fetchFiat(ctx) }()
	go func() { defer wg.Done(); crypto, cryptoErr = fetchCrypto(ctx) }()
	wg.Wait()

	old, _ := load()
	if fiatErr != nil && cryptoErr != nil {
		return old, fmt.Errorf("fetching rates: %w", errors.Join(fiatErr, cryptoErr))
	}
	merged := map[string]float64{}
	maps.Copy(merged, old.USDPer)
	maps.Copy(merged, fiat)
	maps.Copy(merged, crypto)
	updated := time.Now()
	if fiatErr != nil || cryptoErr != nil {
		updated = old.Updated
	}
	r := calc.Rates{USDPer: merged, Updated: updated}
	// The contract errors only on a failed fetch; an unwritable cache costs the next start
	// a refetch and nothing more.
	_ = save(r)
	return r, nil
}

func fetchFiat(ctx context.Context) (map[string]float64, error) {
	var body struct {
		Result string             `json:"result"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := getJSON(ctx, fiatURL, &body); err != nil {
		return nil, err
	}
	if body.Result != "success" {
		return nil, fmt.Errorf("fiat rates: result %q", body.Result)
	}
	out := map[string]float64{}
	for code, perUSD := range body.Rates {
		if perUSD > 0 && code != "USD" {
			out[code] = 1 / perUSD
		}
	}
	if len(out) == 0 {
		return nil, errors.New("fiat rates: empty response")
	}
	return out, nil
}

func fetchCrypto(ctx context.Context) (map[string]float64, error) {
	ids := slices.Sorted(maps.Values(coinIDs))
	q := url.Values{"ids": {strings.Join(ids, ",")}, "vs_currencies": {"usd"}}
	var body map[string]struct {
		USD float64 `json:"usd"`
	}
	if err := getJSON(ctx, cryptoURL+"?"+q.Encode(), &body); err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for code, id := range coinIDs {
		if p, ok := body[id]; ok && p.USD > 0 {
			out[code] = p.USD
		}
	}
	if len(out) == 0 {
		return nil, errors.New("crypto prices: empty response")
	}
	return out, nil
}

func getJSON(ctx context.Context, u string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "tumi")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", req.URL.Host, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(into)
}

func cachePath() (string, error) {
	if dir := os.Getenv("TUMI_CACHE_DIR"); dir != "" {
		return filepath.Join(dir, "rates.json"), nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tumi", "rates.json"), nil
}

func load() (calc.Rates, error) {
	path, err := cachePath()
	if err != nil {
		return calc.Rates{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return calc.Rates{}, err
	}
	var c cacheFile
	if err := json.Unmarshal(data, &c); err != nil {
		return calc.Rates{}, err
	}
	return calc.Rates{USDPer: c.USDPer, Updated: c.Updated}, nil
}

// save writes the cache atomically: a temp file in the same directory, then rename.
func save(r calc.Rates) error {
	path, err := cachePath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(cacheFile{Updated: r.Updated, USDPer: r.USDPer})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "rates-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // no-op after a successful rename
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
