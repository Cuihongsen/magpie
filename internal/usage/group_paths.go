package usage

import (
	"strings"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// PathNode is one routing group where a period's requests put it: Totals is
// every call whose path starts here, so a group nested inside another is
// counted in both, as the call passed through both; Own is the calls that
// ended here, answered by this group's own members rather than handed to a
// group inside it; Children are the groups the calls here went on to.
type PathNode struct {
	ID string
	Totals
	Own      int
	Children []*PathNode
}

// PathTree is a period's routing groups as the paths its requests took: a
// root for each group a request named, and under it the groups it was
// handed into, however deep. Totals holds every call once, so the roots add
// up to it as the flat list of groups does not.
type PathTree struct {
	Period Period
	Totals Totals
	Roots  []*PathNode
}

// GroupPaths walks the ledger since the period began, a request's recorded
// path (Record.RoutingGroups, outermost first) saying where it stands: it
// counts in every group of its path and ends in the last. A record of
// before the gateway kept the path, or one that named a group, counts under
// the group it named, as the summary counts it.
func GroupPaths(p Period, now time.Time) PathTree {
	out := PathTree{Period: p}
	priceOf := Pricer()
	nodes := map[string]*PathNode{}
	roots := map[string]*PathNode{}
	Visit(p.Since(now), func(r Record) {
		if r.IsRejected() {
			return
		}
		chain := requestGroups(r)
		if len(chain) == 0 {
			return
		}
		pr := priceOf(r)
		out.Totals.add(r, pr)
		parent, prefix := (*PathNode)(nil), ""
		for i, id := range chain {
			key := prefix + "\x1f" + id
			n := nodes[key]
			if n == nil {
				n = &PathNode{ID: id}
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
	out.Roots = make([]*PathNode, 0, len(roots))
	for _, n := range roots {
		out.Roots = append(out.Roots, n)
	}
	return out
}

// requestGroups is the routing groups r passed through, outermost first, the
// same ones the summary counts it in: a repeat is kept once.
func requestGroups(r Record) []string {
	ids := r.RoutingGroups
	if len(ids) == 0 {
		if id, ok := GroupOfRequest(r.Requested); ok {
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

// GroupOfRequest is the routing group a request's model names, when it
// names one: group/<id>, with an agent's effort level after its id and
// Claude Code's [1m] taken off.
func GroupOfRequest(req string) (string, bool) {
	id, ok := provider.GroupIDOf(req)
	if !ok {
		return "", false
	}
	if i := strings.LastIndexByte(id, ':'); i > 0 {
		id = id[:i]
	}
	return id, id != ""
}
