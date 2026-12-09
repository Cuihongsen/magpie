package usage

import "testing"

// TestAgentOfForms: a request's agent is found by its name, an alias, a
// User-Agent's prefix and a plugin's own lists, as it was when AgentOf read
// the agents' whole list each call; anything else keeps its product name.
func TestAgentOfForms(t *testing.T) {
	own := indexAgents([]Known{
		{ID: "claude", Name: "Claude Code", Names: []string{"claude", "claude-code"}, UA: []string{"claude-cli", "claude"}},
		{ID: "cursor-local", Name: "Cursor", Names: []string{"cursor-local"}, UA: []string{"cursor"}},
		{ID: "codex", Name: "Codex", Names: []string{"codex"}, UA: []string{"codex"}},
		// listed first, so its prefix answers before the longer one below,
		// as the list's order decides it
		{ID: "first", Names: []string{"first"}, UA: []string{"overlap"}},
		{ID: "second", Names: []string{"second"}, UA: []string{"overlap-more"}},
	})
	more := func() []Known {
		return []Known{{ID: "plugin-agent", Name: "A plugin's", Names: []string{"plugin-agent", "plugin-alias"}, UA: []string{"plugin-ua"}}}
	}
	for _, tc := range []struct {
		ua, want string
	}{
		// a name, in any case, and an alias
		{"Claude-Code/2.1.296", "claude"},
		{"claude-code/1.0", "claude"},
		// a prefix
		{"Claude-CLI/1.0", "claude"},
		// a prefix, its name no agent has
		{"cursor/1.0", "cursor-local"},
		// the list's order, not the longest prefix
		{"overlap-more/1", "first"},
		// a plugin's name and its prefix
		{"plugin-alias/1", "plugin-agent"},
		{"plugin-ua/2", "plugin-agent"},
		// no agent: the client's own name, and a browser naming none
		{"python-httpx/0.27", "python-httpx"},
		{"Mozilla/5.0", "other"},
	} {
		if got := agentOf(own, more, tc.ua); got != tc.want {
			t.Errorf("agentOf(%q) = %q, want %q", tc.ua, got, tc.want)
		}
	}
}

// TestAgentOfAllocatesNothing: a name magpie knows is answered out of the
// index built once, without allocating. Every call built the agents' whole
// list before (some 20 KB), for every request and every row of a page's
// fold: half of all a magpie at rest allocated.
func TestAgentOfAllocatesNothing(t *testing.T) {
	own := indexAgents([]Known{
		{ID: "claude", Name: "Claude Code", Names: []string{"claude", "claude-code"}, UA: []string{"claude"}},
		{ID: "codex", Name: "Codex", Names: []string{"codex"}, UA: []string{"codex"}},
	})
	r := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if got := agentOf(own, nil, "codex/1.0"); got != "codex" {
				b.Fatalf("agentOf(%q) = %q, want codex", "codex/1.0", got)
			}
		}
	})
	if got := r.AllocedBytesPerOp(); got != 0 {
		t.Fatalf("agentOf allocated %d bytes a call, want none", got)
	}
}
