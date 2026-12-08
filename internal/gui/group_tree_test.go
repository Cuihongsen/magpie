package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/usage"
)

// A period's routing groups are drawn as the paths the requests took: a
// group handed into is a step in under the group that handed into it, its
// figures the calls of that branch, and the totals count each request
// once — a group nested under two groups is two places in the tree but one
// request. A call of before the paths were recorded counts under the group
// it named, and a rejected call is in neither.
func TestGroupTree(t *testing.T) {
	sandboxHome(t)
	groupTreeRead.Lock()
	groupTreeRead.at, groupTreeRead.out = nil, nil
	groupTreeRead.Unlock()
	t.Cleanup(func() {
		groupTreeRead.Lock()
		groupTreeRead.at, groupTreeRead.out = nil, nil
		groupTreeRead.Unlock()
	})
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"cheap/m-cheap": {Input: new(float64(1)), Output: new(float64(2)), CacheRead: new(float64(0.1)), CacheWrite: new(float64(1.25))},
		"dear/m-dear":   {Input: new(float64(5)), Output: new(float64(25)), CacheRead: new(float64(0.5)), CacheWrite: new(float64(6.25))},
	}}); err != nil {
		t.Fatal(err)
	}
	for id, model := range map[string]string{"cheap": "m-cheap", "dear": "m-dear"} {
		if err := provider.Save(provider.Provider{ID: id, Name: id, Key: "k" + id, Chat: "http://127.0.0.1:1/v1", Models: []string{model}}); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	groupRoutes(mux)
	for _, body := range []string{
		`{"id":"inner","name":"Inner","members":["dear/m-dear"]}`,
		`{"id":"outer","name":"Outer","members":["cheap/m-cheap","group/inner"]}`,
		`{"id":"other","name":"Other","members":["cheap/m-cheap","group/inner"]}`,
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/groups/save", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	now := time.Now()
	for _, r := range []usage.Record{
		// outer handed the call into inner: 1M in, counted in both
		{Requested: "group/outer", RoutingGroups: []string{"outer", "inner"}, Provider: "cheap", Model: "m-cheap", Input: 1_000_000},
		{Requested: "group/outer", RoutingGroups: []string{"outer", "inner"}, Provider: "cheap", Model: "m-cheap", Input: 2_000_000},
		// outer answered it itself: it stopped there
		{Requested: "group/outer", RoutingGroups: []string{"outer"}, Provider: "cheap", Model: "m-cheap", Input: 3_000_000},
		// inner asked for on its own: a root too
		{Requested: "group/inner", RoutingGroups: []string{"inner"}, Provider: "dear", Model: "m-dear", Input: 4_000_000},
		// of before the path was kept: the group it named
		{Requested: "group/outer", Provider: "cheap", Model: "m-cheap", Input: 500_000},
		// handed on: tokens counted, no call anywhere
		{Requested: "group/outer", RoutingGroups: []string{"outer", "inner"}, Provider: "cheap", Model: "m-cheap", Input: 7_000_000, HandedOn: true},
		// rejected: in neither
		{Requested: "group/outer", RoutingGroups: []string{"outer"}, Provider: "cheap", Model: "m-cheap", Input: 9_000_000, Status: 400, Rejected: true},
	} {
		r.Time = now.Add(-time.Hour)
		if r.Status == 0 {
			r.Status = 200
		}
		usage.Append(r)
	}

	treeMux := http.NewServeMux()
	groupTreeRoutes(treeMux)
	w := httptest.NewRecorder()
	treeMux.ServeHTTP(w, httptest.NewRequest("GET", "/api/usage/group-tree?period=7d", nil))
	var got groupTree
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	if got.Period != "7d" {
		t.Fatalf("period: %q", got.Period)
	}
	// 1+2+3+.5+4 = 10.5M in; the handed-on 7M is no call but its tokens are
	if want := 17_500_000; got.Totals.Input != want {
		t.Fatalf("totals input: %d, want %d", got.Totals.Input, want)
	}
	if want := 5; got.Totals.Calls != want {
		t.Fatalf("totals calls: %d, want %d", got.Totals.Calls, want)
	}
	if len(got.Roots) != 2 {
		t.Fatalf("roots: %+v", got.Roots)
	}
	// tokens most first: outer (6.5M), then inner asked for on its own (4M)
	outer, inner := got.Roots[0], got.Roots[1]
	if outer.ID != "outer" || outer.Name != "Outer" || inner.ID != "inner" || inner.Name != "Inner" {
		t.Fatalf("roots: %q/%q, %q/%q", outer.ID, outer.Name, inner.ID, inner.Name)
	}
	if outer.Calls != 4 || outer.Own != 2 {
		t.Fatalf("outer: %d calls, %d answered here (want 4, 2)", outer.Calls, outer.Own)
	}
	if len(outer.Children) != 1 {
		t.Fatalf("outer children: %+v", outer.Children)
	}
	step := outer.Children[0]
	if step.ID != "inner" || step.Calls != 2 || step.Own != 2 || len(step.Children) != 0 {
		t.Fatalf("inner under outer: %+v", step)
	}
	if want := []string{"other", "outer"}; len(step.Inside) != 2 || step.Inside[0] != want[0] || step.Inside[1] != want[1] {
		t.Fatalf("inner inside: %v, want %v", step.Inside, want)
	}
	if inner.Calls != 1 || inner.Own != 1 {
		t.Fatalf("inner root: %d calls, %d answered here (want 1, 1)", inner.Calls, inner.Own)
	}
	// a group nested inside another is one group in the count
	if n := countTreeForTest(got.Roots); n != 2 {
		t.Fatalf("distinct groups: %d, want 2", n)
	}
}

// countTreeForTest is how many distinct groups a tree names.
func countTreeForTest(nodes []*groupTreeNode) int {
	seen := map[string]bool{}
	var walk func([]*groupTreeNode)
	walk = func(ns []*groupTreeNode) {
		for _, n := range ns {
			seen[n.ID] = true
			walk(n.Children)
		}
	}
	walk(nodes)
	return len(seen)
}
