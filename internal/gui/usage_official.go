package gui

import (
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

// usageOfficial says what a period's calls would have cost at the list
// price each model's maker charges for it, beside what they cost at the
// prices in effect: the difference is what the cheaper providers, plans and
// free models saved, told where the bill is read.
type usageOfficial struct {
	Period   string          `json:"period"`
	Actual   float64         `json:"actual"`
	Official float64         `json:"official"`
	Calls    int             `json:"calls"`
	Unpriced int             `json:"unpriced,omitempty"`
	Models   []officialModel `json:"models"`
}

// officialModel is one model's calls in the period: what they cost and what
// the same tokens would have cost at its maker's price.
type officialModel struct {
	Model      string  `json:"model"`
	Calls      int     `json:"calls"`
	Input      int     `json:"input"`
	Output     int     `json:"output"`
	CacheRead  int     `json:"cache_read"`
	CacheWrite int     `json:"cache_write"`
	Actual     float64 `json:"actual"`
	Official   float64 `json:"official"`
}

// officialKept is how long one reading of a period is answered again: a new
// call or two moves the sum by cents, and the page asks on every draw.
const officialKept = time.Minute

var officialSaved struct {
	sync.Mutex
	at  map[usage.Period]time.Time
	out map[usage.Period]usageOfficial
}

// usageOfficialSavings is the period's comparison as of now, read again at
// most once a minute (officialKept).
func usageOfficialSavings(now time.Time, p usage.Period) usageOfficial {
	officialSaved.Lock()
	defer officialSaved.Unlock()
	if out, ok := officialSaved.out[p]; ok {
		if at := officialSaved.at[p]; now.Sub(at) >= 0 && now.Sub(at) < officialKept {
			return out
		}
	}
	out := sumOfficial(now, p)
	if officialSaved.out == nil {
		officialSaved.at = map[usage.Period]time.Time{}
		officialSaved.out = map[usage.Period]usageOfficial{}
	}
	officialSaved.at[p], officialSaved.out[p] = now, out
	return out
}

// sumOfficial prices each call of the period twice: at the price in effect,
// as the Usage page counts it (usage.Pricer), and at its maker's list price
// for the tokens it used. A try handed on, a call never sent and one of no
// tokens are not calls; one whose price is unknown on either side is counted
// apart and in neither sum, as the routing groups' savings count theirs.
func sumOfficial(now time.Time, p usage.Period) usageOfficial {
	out := usageOfficial{Period: string(p), Models: []officialModel{}}
	byModel := map[string]*officialModel{}
	price := usage.Pricer()
	usage.Visit(p.Since(now), func(r usage.Record) {
		if r.HandedOn || r.IsRejected() || r.Input+r.Output+r.CacheRead+r.CacheWrite == 0 {
			return
		}
		paid := price(r)
		maker, ok := makerPriceOf(r)
		m := byModel[r.Model]
		if m == nil {
			m = &officialModel{Model: r.Model}
			byModel[r.Model] = m
		}
		if paid == nil || !ok {
			m.Unpriced++
			out.Unpriced++
			return
		}
		// the maker's price for the same tokens, its peak hours included: the
		// call's own cost when reported is not what the maker would charge
		official := maker.In(r.Time).CostSplit(r.Input, r.Output, r.CacheRead, r.CacheWrite, r.CacheWrite1h)
		actual := r.CostAt(*paid)
		m.Calls++
		m.Input += r.Input
		m.Output += r.Output
		m.CacheRead += r.CacheRead
		m.CacheWrite += r.CacheWrite
		m.Actual += actual
		m.Official += official
		out.Calls++
		out.Actual += actual
		out.Official += official
	})
	for _, m := range byModel {
		if m.Calls > 0 {
			out.Models = append(out.Models, *m)
		}
	}
	sort.Slice(out.Models, func(i, j int) bool {
		a, b := out.Models[i], out.Models[j]
		if sa, sb := a.Official-a.Actual, b.Official-b.Actual; sa != sb {
			return sa > sb
		}
		return a.Model < b.Model
	})
	return out
}

// makerPriceOf is the price the model a call ran at is listed at by its
// maker, its peak hours marked for Price.In: the model as the call names it,
// else the one the vendor's reply said answered, as a price is found for a
// call. ok is false when no maker lists it.
func makerPriceOf(r usage.Record) (catalog.Price, bool) {
	names := []string{r.Model}
	if r.Served != "" && r.Served != r.Model {
		names = append(names, r.Served)
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		pr, ok := provider.MakerPrice(name)
		if !ok {
			continue
		}
		if k := provider.MakerPeak(name, pr); k != "" {
			pr.Peak = k
		}
		return pr, true
	}
	return catalog.Price{}, false
}

// usageOfficialRoutes serves the comparison: the period's calls at each
// model maker's own list price, beside what they cost at the prices in
// effect.
func usageOfficialRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/usage/official", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, usageOfficialSavings(usage.Clock(), periodOf(r.URL.Query().Get("period"))))
	})
}
