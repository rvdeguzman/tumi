package rates

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// serve points the source URLs at a local server answering with body, or with status 500
// when body is empty.
func serve(t *testing.T, target *string, body string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body == "" {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	old := *target
	*target = srv.URL
	t.Cleanup(func() { *target = old })
}

const (
	fiatOK   = `{"result":"success","rates":{"USD":1,"EUR":0.8,"GBP":0.5}}`
	cryptoOK = `{"bitcoin":{"usd":50000},"ethereum":{"usd":2000}}`
)

func writeCache(t *testing.T, dir string, c cacheFile) {
	t.Helper()
	data, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(dir, "rates.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshMergesAndCaches(t *testing.T) {
	t.Setenv("TUMI_CACHE_DIR", t.TempDir())
	serve(t, &fiatURL, fiatOK)
	serve(t, &cryptoURL, cryptoOK)

	r, err := Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"EUR": 1.25, "GBP": 2, "BTC": 50000, "ETH": 2000}
	for code, usd := range want {
		if r.USDPer[code] != usd {
			t.Errorf("USDPer[%s] = %v, want %v", code, r.USDPer[code], usd)
		}
	}
	if _, ok := r.USDPer["USD"]; ok {
		t.Error("USD must stay implicit")
	}

	cached, stale := Cached()
	if stale || cached.USDPer["BTC"] != 50000 || cached.USDPer["EUR"] != 1.25 {
		t.Errorf("Cached() = %v, stale %v; want the refreshed rates, fresh", cached, stale)
	}
}

func TestRefreshKeepsCachedPricesOfFailedSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TUMI_CACHE_DIR", dir)
	writeCache(t, dir, cacheFile{Updated: time.Now().Add(-time.Hour), USDPer: map[string]float64{"EUR": 9, "BTC": 1000}})
	serve(t, &fiatURL, fiatOK)
	serve(t, &cryptoURL, "")

	r, err := Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.USDPer["EUR"] != 1.25 || r.USDPer["BTC"] != 1000 {
		t.Errorf("got EUR %v BTC %v, want fresh EUR 1.25 and cached BTC 1000", r.USDPer["EUR"], r.USDPer["BTC"])
	}
}

// A refresh where one source fails must not mark the cache fresh, or the failed source's
// prices would not be retried for MaxAge.
func TestPartialRefreshStaysStale(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TUMI_CACHE_DIR", dir)
	updated := time.Now().Add(-48 * time.Hour)
	writeCache(t, dir, cacheFile{Updated: updated, USDPer: map[string]float64{"EUR": 9, "BTC": 1000}})
	serve(t, &fiatURL, fiatOK)
	serve(t, &cryptoURL, "")

	r, err := Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Updated.Equal(updated) {
		t.Errorf("Updated = %v, want the cache's %v", r.Updated, updated)
	}
	if cached, stale := Cached(); !stale || cached.USDPer["EUR"] != 1.25 {
		t.Errorf("Cached() = %v, stale %v; want the fresh EUR price, still stale", cached, stale)
	}
}

func TestRefreshErrorsWhenNothingFetched(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TUMI_CACHE_DIR", dir)
	writeCache(t, dir, cacheFile{Updated: time.Now().Add(-48 * time.Hour), USDPer: map[string]float64{"EUR": 9}})
	serve(t, &fiatURL, "")
	serve(t, &cryptoURL, `{"result":"error"}`)

	if _, err := Refresh(context.Background()); err == nil {
		t.Fatal("want an error when both sources fail")
	}
	if r, stale := Cached(); !stale || r.USDPer["EUR"] != 9 {
		t.Errorf("cache must be left alone: got %v, stale %v", r, stale)
	}
}

func TestRefreshHonoursContext(t *testing.T) {
	t.Setenv("TUMI_CACHE_DIR", t.TempDir())
	serve(t, &fiatURL, fiatOK)
	serve(t, &cryptoURL, cryptoOK)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Refresh(ctx); err == nil {
		t.Fatal("want an error from a cancelled context")
	}
}

func TestCached(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TUMI_CACHE_DIR", dir)

	if r, stale := Cached(); !stale || r.USDPer != nil {
		t.Errorf("no cache: got %v, stale %v; want zero rates, stale", r, stale)
	}

	writeCache(t, dir, cacheFile{Updated: time.Now().Add(-MaxAge - time.Minute), USDPer: map[string]float64{"EUR": 1.1}})
	if r, stale := Cached(); !stale || r.USDPer["EUR"] != 1.1 {
		t.Errorf("old cache: got %v, stale %v; want its rates, stale", r, stale)
	}

	writeCache(t, dir, cacheFile{Updated: time.Now(), USDPer: map[string]float64{"EUR": 1.1}})
	if _, stale := Cached(); stale {
		t.Error("fresh cache reported stale")
	}
}
