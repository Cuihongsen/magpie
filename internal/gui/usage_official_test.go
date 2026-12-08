package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/usage"
)

// A period's calls at each model maker's own list price beside what they
// cost at the prices in effect: the maker's price of the model that ran, a
// peak hour's doubled, and the calls whose maker price is unknown counted
// apart and in neither sum; a try handed on and a call of no tokens are no
// calls.
func TestUsageOfficial(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local) // a Saturday
	officialFixture(t)
	for _, r := range []usage.Record{
		// an hour before now, Saturday 03:00 UTC: no peak
		{Requested: "deepseek-v4-flash", Provider: "relay", Model: "deepseek-v4-flash", Input: 1_000_000, Output: 100_000, Time: now.Add(-time.Hour), Status: 200},
		// Friday 02:00 UTC: DeepSeek's peak hours, the official price doubled
		{Requested: "deepseek-v4-flash", Provider: "relay", Model: "deepseek-v4-flash", Input: 1_000_000, Time: time.Date(2026, 12, 4, 2, 0, 0, 0, time.UTC), Status: 200},
		// a try that failed and handed on: the next one is the call
		{Requested: "deepseek-v4-flash", Provider: "relay", Model: "deepseek-v4-flash", Input: 5_000_000, HandedOn: true, Time: now.Add(-2 * time.Hour), Status: 200},
		// canceled before a token: no call
		{Requested: "deepseek-v4-flash", Provider: "relay", Model: "deepseek-v4-flash", Status: 499, Time: now.Add(-3 * time.Hour)},
		// no maker lists it: counted, in neither sum
		{Requested: "mystery-1", Provider: "relay", Model: "mystery-1", Input: 1_000_000, Time: now.Add(-4 * time.Hour), Status: 200},
	} {
		usage.Append(r)
	}
	got := usageOfficialSavings(now, usage.All)
	near := func(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }
	// actual 0.12 + 0.10, official 0.21 + 0.30
	if got.Calls != 2 || got.Unpriced != 1 || !near(got.Actual, 0.22) || !near(got.Official, 0.51) {
		t.Fatalf("%+v", got)
	}
	if len(got.Models) != 1 || got.Models[0].Model != "deepseek-v4-flash" || got.Models[0].Calls != 2 || !near(got.Models[0].Official, 0.51) {
		t.Fatalf("models %+v", got.Models)
	}
	// the answer the page asks for
	mux := http.NewServeMux()
	usageRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/usage/official?period=all", nil))
	var page usageOfficial
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	if page.Calls != 2 || !near(page.Official, 0.51) {
		t.Fatalf("%+v", page)
	}
}

// officialFixture: DeepSeek's own catalog lists the model, a relay bills it
// at the user's cheaper price.
func officialFixture(t *testing.T) {
	t.Helper()
	sandboxHome(t)
	officialSaved.Lock()
	officialSaved.out = nil
	officialSaved.Unlock()
	if err := os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{
	  "deepseek":{"id":"deepseek","name":"DeepSeek","models":{
	    "deepseek-v4-flash":{"id":"deepseek-v4-flash","name":"DeepSeek V4 Flash","cost":{"input":0.15,"output":0.60,"cache_read":0.003}}}},
	  "relay":{"id":"relay","name":"Relay","models":{
	    "deepseek-v4-flash":{"id":"deepseek-v4-flash","name":"DeepSeek V4 Flash"}}}}`
	if err := os.WriteFile(catalog.CachePath(), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	cheapIn, cheapOut, cheapRead, cheapWrite := 0.10, 0.20, 0.002, 0.001
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"relay/deepseek-v4-flash": {Input: &cheapIn, Output: &cheapOut, CacheRead: &cheapRead, CacheWrite: &cheapWrite},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "krelay", Chat: "http://127.0.0.1:1/v1", Models: []string{"deepseek-v4-flash"}}); err != nil {
		t.Fatal(err)
	}
}
