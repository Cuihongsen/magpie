package usage

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestSummaryRoutingGroupsKeepsActualPaths(t *testing.T) {
	now := time.Now()
	var records []Record
	data := `[{"provider":"a","req":"group/main","routing_groups":["main","primary"],"in":10,"status":429,"handed_on":true},{"provider":"b","req":"group/main","routing_groups":["main","free"],"in":20,"out":5,"status":200},{"req":"group/old","in":7,"status":200},{"req":"vendor/model","in":3,"status":200}]`
	if err := json.Unmarshal([]byte(data), &records); err != nil {
		t.Fatal(err)
	}
	for i := range records {
		records[i].Time = now
	}
	encoded, err := json.Marshal(summarize(All, now, records))
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Calls         int `json:"calls"`
		RoutingGroups []struct {
			ID    string `json:"id"`
			Calls int    `json:"calls"`
			Input int    `json:"input"`
		} `json:"routingGroups"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	groups := make(map[string]struct{ calls, input int })
	for _, group := range result.RoutingGroups {
		groups[group.ID] = struct{ calls, input int }{group.Calls, group.Input}
	}
	for id, want := range map[string]struct{ calls, input int }{
		"main": {1, 30}, "primary": {0, 10}, "free": {1, 20}, "old": {1, 7},
	} {
		if got := groups[id]; got != want {
			t.Errorf("%s: got %+v, want %+v", id, got, want)
		}
	}
	if len(groups) != 4 || result.Calls != 3 {
		t.Fatalf("groups=%v global calls=%d", groups, result.Calls)
	}
}

// A group in a group counts the calls of the whole chain (each group in
// it counts them), but only the group the chain ended on served them:
// Direct says what each group answered itself.
func TestSummaryRoutingGroupsDirectIsTheChainEndsOn(t *testing.T) {
	now := time.Now()
	var records []Record
	data := `[{"provider":"a","req":"group/main","routing_groups":["main","primary"],"in":10,"status":429,"handed_on":true},{"provider":"b","req":"group/main","routing_groups":["main","free"],"in":20,"out":5,"status":200},{"req":"group/old","in":7,"status":200}]`
	if err := json.Unmarshal([]byte(data), &records); err != nil {
		t.Fatal(err)
	}
	for i := range records {
		records[i].Time = now
	}
	encoded, err := json.Marshal(summarize(All, now, records))
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		RoutingGroups []struct {
			ID     string `json:"id"`
			Input  int    `json:"input"`
			Output int    `json:"output"`
			Direct struct {
				Input  int `json:"input"`
				Output int `json:"output"`
			} `json:"direct"`
		} `json:"routingGroups"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	direct := map[string]int{}
	for _, g := range result.RoutingGroups {
		direct[g.ID] = g.Direct.Input + g.Direct.Output
	}
	for id, want := range map[string]int{
		// the group each chain ended on served it; main's calls both
		// went on into its groups
		"main": 0, "primary": 10, "free": 25, "old": 7,
	} {
		if got := direct[id]; got != want {
			t.Errorf("%s: direct %d, want %d", id, got, want)
		}
	}
}

func TestRoutingGroupsSurvivePackedIndex(t *testing.T) {
	chunk := &rowChunk{}
	for i := 0; i < 100; i++ {
		chunk.add(Row{Record: Record{Time: time.Now(), Requested: "group/outer", RoutingGroups: []string{"outer", "inner"}}}, "", int64(i), false)
	}
	packed := chunk.pack()
	if len(packed.Archive) == 0 {
		t.Fatal("fixture did not produce a packed index")
	}
	unpacked := packed.unpack()
	if unpacked == nil || !slices.Equal(unpacked.row(0).RoutingGroups, []string{"outer", "inner"}) {
		t.Fatalf("routing groups lost in packed index: %+v", unpacked)
	}
}
