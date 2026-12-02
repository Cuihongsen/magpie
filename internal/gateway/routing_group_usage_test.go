package gateway

import (
	"slices"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

func TestNestedRoutingGroupsRecordedForAnswer(t *testing.T) {
	fresh(t)
	upstream := &scripted{replies: []reply{{200, "application/json", `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":30,"completion_tokens":5}}`}}}
	scriptedOn(t, "vendor", provider.Chat, upstream)
	for _, group := range []provider.Group{
		{Name: "Inner", Members: []string{"vendor/m"}, Routing: provider.Ordered},
		{Name: "Outer", Members: []string{"group/inner"}, Routing: provider.Ordered},
	} {
		if err := provider.SaveGroup(group); err != nil {
			t.Fatal(err)
		}
	}
	code, body := postAs(t, New(), "", `{"model":"group/outer","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	records := usage.Load(time.Time{})
	if len(records) != 1 || !slices.Equal(records[0].RoutingGroups, []string{"outer", "inner"}) {
		t.Fatalf("usage records: %+v", records)
	}
}

func TestRoutingGroupUsageRecordsFallbackPath(t *testing.T) {
	fresh(t)
	scriptedOn(t, "bad", provider.Chat, &scripted{replies: []reply{{503, "application/json", `{"error":{"message":"unavailable"}}`}}})
	scriptedOn(t, "good", provider.Chat, &scripted{replies: []reply{{200, "application/json", `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":30,"completion_tokens":5}}`}}})
	for _, group := range []provider.Group{
		{Name: "First", Members: []string{"bad/m"}, Routing: provider.Ordered},
		{Name: "Fallback", Members: []string{"good/m"}, Routing: provider.Ordered},
		{Name: "Outer", Members: []string{"group/first", "group/fallback"}, Routing: provider.Ordered},
	} {
		if err := provider.SaveGroup(group); err != nil {
			t.Fatal(err)
		}
	}
	code, body := postAs(t, New(), "", `{"model":"group/outer","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	records := usage.Load(time.Time{})
	if len(records) != 2 || !slices.Equal(records[0].RoutingGroups, []string{"outer", "first"}) || !records[0].HandedOn ||
		!slices.Equal(records[1].RoutingGroups, []string{"outer", "fallback"}) || records[1].HandedOn {
		t.Fatalf("usage records: %+v", records)
	}
	groups := map[string]int{}
	for _, group := range usage.Summarize(usage.All).RoutingGroups {
		groups[group.ID] = group.Input
	}
	if groups["outer"] != 30 || groups["fallback"] != 30 || groups["first"] != 0 || len(groups) != 3 {
		t.Fatalf("routing group totals: %+v", groups)
	}
}
