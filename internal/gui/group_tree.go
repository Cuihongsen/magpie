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

// groupTreeNode is one routing group where the requests put it, named as the
// page says it: Totals is every call whose path starts here, Own the calls
// that ended here, Inside the groups set up to hand into it, and Children
// the groups it handed them to.
type groupTreeNode struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	usage.Totals
	Own      int              `json:"own"`
	Inside   []string         `json:"inside,omitempty"`
	Children []*groupTreeNode `json:"children,omitempty"`
}

// groupTree is the period's routing groups as the paths requests took, its
// Totals counted once a request (usage.PathTree).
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

// sumGroupTree is usage.GroupPaths with each group's own name, the groups
// set up to hand into it, and the branches ordered as they are drawn.
func sumGroupTree(now time.Time, p usage.Period) groupTree {
	tree := usage.GroupPaths(p, now)
	out := groupTree{Period: string(p), Totals: tree.Totals}
	names, inside := groupNames()
	var shape func([]*usage.PathNode) []*groupTreeNode
	shape = func(ns []*usage.PathNode) []*groupTreeNode {
		if len(ns) == 0 {
			return nil
		}
		rows := make([]*groupTreeNode, 0, len(ns))
		for _, n := range ns {
			g := &groupTreeNode{ID: n.ID, Name: names[n.ID], Totals: n.Totals, Own: n.Own, Inside: inside[n.ID]}
			g.Children = shape(n.Children)
			rows = append(rows, g)
		}
		return rows
	}
	out.Roots = shape(tree.Roots)
	sortTreeNodes(out.Roots)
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
