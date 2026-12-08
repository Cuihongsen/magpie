package gui

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

// groupTreeKept is how long a period's tree is kept, as the savings and the
// official prices are (savingsKept).
const groupTreeKept = time.Minute

// groupTreeNode is one routing group where the requests put it: Totals is
// every call whose path starts here, so a group nested inside another is
// counted in both, as the call passed through both, and Own is the calls
// that ended here, answered by this group's own members rather than handed
// to a group inside it. Children are the groups the calls here went on to,
// in the order they are drawn.
type groupTreeNode struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	usage.Totals
	// Own is the calls of Totals that stopped at this group: Totals.Calls
	// is Own plus every child's Calls.
	Own int `json:"own"`
	// Inside names the groups set up to hand into this one (the groups
	// whose members include it), whoever the calls came in through: a
	// group that is also entered directly says it is nested.
	Inside   []string         `json:"inside,omitempty"`
	Children []*groupTreeNode `json:"children,omitempty"`
}

// groupTree is the period's routing groups as the paths requests took: a
// root for each group a request named, and under it the groups that
// request was handed into, however deep. Totals holds every call once, so
// the roots add up to it as the flat list of groups does not.
type groupTree struct {
	Period string           `json:"period"`
	Totals usage.Totals     `json:"totals"`
	Roots  []*groupTreeNode `json:"roots"`
}

var groupTreeRead struct {
	sync.Mutex
	at  map[usage.Period]time.Time
	out map[usage.Period]groupTree
}

// groupTreeUse is sumGroupTree as of now, kept a period a minute
// (groupTreeKept): the page asks as it draws the tab.
func groupTreeUse(now time.Time, p usage.Period) groupTree {
	groupTreeRead.Lock()
	defer groupTreeRead.Unlock()
	if at, ok := groupTreeRead.at[p]; ok && now.Sub(at) >= 0 && now.Sub(at) < groupTreeKept {
		return groupTreeRead.out[p]
	}
	out := sumGroupTree(now, p)
	if groupTreeRead.at == nil {
		groupTreeRead.at, groupTreeRead.out = map[usage.Period]time.Time{}, map[usage.Period]groupTree{}
	}
	groupTreeRead.at[p], groupTreeRead.out[p] = now, out
	return out
}

// sumGroupTree walks the period's ledger once, a request's RoutingGroups
// (the groups it passed through, outermost first) saying where it stands:
// it counts in every group of its path, and ends in the last. A record of
// before the gateway kept the path (or one that named a group) counts under
// the group it named, as the summary counts it.
func sumGroupTree(now time.Time, p usage.Period) groupTree {
	out := groupTree{Period: string(p)}
	priceOf := usage.Pricer()
	nodes := map[string]*groupTreeNode{}
	roots := map[string]*groupTreeNode{}
	usage.Visit(p.Since(now), func(r usage.Record) {
		if r.IsRejected() {
			return
		}
		chain := routeChain(r)
		if len(chain) == 0 {
			return
		}
		pr := priceOf(r)
		out.Totals.add(r, pr)
		parent, prefix := (*groupTreeNode)(nil), ""
		for i, id := range chain {
			key := prefix + "\x1f" + id
			n := nodes[key]
			if n == nil {
				n = &groupTreeNode{ID: id}
				nodes[key] = n
				if parent == nil {
					roots[id] = n
				} else {
					parent.Children = append(parent.Children, n)
				}
			}
			n.Totals.add(r, pr)
			if i == len(chain)-1 && !r.HandedOn {
				n.Own++
			}
			parent, prefix = n, key
		}
	})
	names, inside := groupNames()
	for _, n := range nodes {
		n.Name = names[n.ID]
		n.Inside = inside[n.ID]
	}
	out.Roots = make([]*groupTreeNode, 0, len(roots))
	for _, n := range roots {
		out.Roots = append(out.Roots, n)
	}
	sortTreeNodes(out.Roots)
	return out
}

// routeChain is the routing groups r passed through, outermost first, the
// same ones the summary counts it in: a repeat is kept once.
func routeChain(r usage.Record) []string {
	ids := r.RoutingGroups
	if len(ids) == 0 {
		if id, ok := savingGroupOf(r.Requested); ok {
			return []string{id}
		}
		return nil
	}
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// groupNames is each group's own name, and the groups set up to hand into
// each one (a group's members that are groups, as group/<id>).
func groupNames() (map[string]string, map[string][]string) {
	names := map[string]string{}
	inside := map[string][]string{}
	for _, g := range provider.Groups() {
		names[g.ID] = g.Name
		for _, m := range g.Members {
			id := strings.TrimPrefix(m, "group/")
			if id == m || id == "" {
				continue
			}
			inside[id] = append(inside[id], g.ID)
		}
	}
	for id, by := range inside {
		sort.Strings(by)
		inside[id] = by
	}
	return names, inside
}

// sortTreeNodes orders siblings by tokens, then calls, then id, and their
// children likewise: what took the most stands first.
func sortTreeNodes(ns []*groupTreeNode) {
	sort.SliceStable(ns, func(i, j int) bool {
		if a, b := ns[i].Tokens(), ns[j].Tokens(); a != b {
			return a > b
		}
		if ns[i].Calls != ns[j].Calls {
			return ns[i].Calls > ns[j].Calls
		}
		return ns[i].ID < ns[j].ID
	})
	for _, n := range ns {
		sortTreeNodes(n.Children)
	}
}

func groupTreeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/usage/group-tree", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, groupTreeUse(usage.Clock(), periodOf(r.URL.Query().Get("period"))))
	})
}
