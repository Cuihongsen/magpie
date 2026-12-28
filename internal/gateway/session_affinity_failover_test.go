package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

type sessionAffinityUpstream struct {
	mu       sync.Mutex
	failures map[string]int
	tried    []string
}

func (u *sessionAffinityUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	io.ReadAll(r.Body)
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	u.mu.Lock()
	u.tried = append(u.tried, key)
	status := u.failures[key]
	u.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if status != 0 {
		w.WriteHeader(status)
		io.WriteString(w, `{"error":{"message":"upstream unavailable"}}`)
		return
	}
	io.WriteString(w, `{"id":"x","choices":[{"index":0,"message":{"role":"assistant","content":"from `+key+`"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3000,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":2500}}}`)
}

func TestGroupSessionAffinityMovesOnEveryUpstreamFailure(t *testing.T) {
	for _, status := range []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusPaymentRequired,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusMethodNotAllowed,
		http.StatusRequestTimeout,
		http.StatusConflict,
		http.StatusRequestEntityTooLarge,
		http.StatusUnsupportedMediaType,
		http.StatusUnprocessableEntity,
		http.StatusTooManyRequests,
		http.StatusUnavailableForLegalReasons,
		http.StatusInternalServerError,
		http.StatusNotImplemented,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		509,
		529,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			fresh(t)
			pause := retryPause
			retryPause = time.Millisecond
			t.Cleanup(func() { retryPause = pause })

			upstream := &sessionAffinityUpstream{}
			up := httptest.NewServer(upstream)
			t.Cleanup(up.Close)
			for _, p := range []provider.Provider{
				{ID: "a", Name: "A", Key: "a-key", Models: []string{"m"}, Chat: up.URL + "/v1"},
				{ID: "b", Name: "B", Key: "b-key", Models: []string{"m"}, Chat: up.URL + "/v1"},
			} {
				if err := provider.Save(p); err != nil {
					t.Fatal(err)
				}
			}
			if err := provider.SaveGroup(provider.Group{
				ID: "g", Name: "G", Members: []string{"a/m", "b/m"}, Routing: provider.Ordered, Affinity: provider.AffinitySession,
			}); err != nil {
				t.Fatal(err)
			}
			s := New()
			first := `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`
			next := `{"model":"group/g","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"from a-key"},{"role":"user","content":"more"}]}`
			if code, body := postAs(t, s, "session", first); code != http.StatusOK || !strings.Contains(body, "from a-key") {
				t.Fatalf("first request: %d %s", code, body)
			}

			upstream.mu.Lock()
			upstream.failures = map[string]int{"a-key": status}
			upstream.mu.Unlock()
			if code, body := postAs(t, s, "session", next); code != http.StatusOK || !strings.Contains(body, "from b-key") {
				t.Fatalf("request after %s: %d %s", http.StatusText(status), code, body)
			}
			upstream.mu.Lock()
			got := append([]string(nil), upstream.tried...)
			upstream.mu.Unlock()
			if !strings.EqualFold(strings.Join(got, " "), "a-key a-key b-key") {
				t.Fatalf("providers tried %v, want the affinity member once then its sibling", got)
			}
		})
	}
}

func TestFailedSessionDoesNotClearAConcurrentAnswer(t *testing.T) {
	fresh(t)
	const key = "group/g|session"
	first := candidate{p: provider.Provider{ID: "a", Key: "a-key"}, model: "m"}
	second := candidate{p: provider.Provider{ID: "b", Key: "b-key"}, model: "m"}

	answered(key, &first, 1, Usage{Input: 100})
	before, ok := stickSnapshot(key)
	if !ok {
		t.Fatal("first answer did not create a stick")
	}
	answered(key, &second, 2, Usage{Input: 100})
	unansweredIfUnchanged(key, before, true)

	got, ok := stickSnapshot(key)
	if !ok || got.who != second.who() {
		t.Fatalf("concurrent answerer was cleared: got %+v, exists %v", got, ok)
	}

	unansweredIfUnchanged(key, got, true)
	if _, ok := stickSnapshot(key); ok {
		t.Fatal("unchanged failed-session stick was retained")
	}
}

func TestGroupSessionAffinityIsForgottenAfterEveryMemberFails(t *testing.T) {
	fresh(t)
	upstream := &sessionAffinityUpstream{}
	up := httptest.NewServer(upstream)
	t.Cleanup(up.Close)
	for _, p := range []provider.Provider{
		{ID: "a", Name: "A", Key: "a-key", Models: []string{"m"}, Chat: up.URL + "/v1", RestCap: provider.RestCapOff},
		{ID: "b", Name: "B", Key: "b-key", Models: []string{"m"}, Chat: up.URL + "/v1", RestCap: provider.RestCapOff},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	group := provider.Group{ID: "g", Name: "G", Members: []string{"a/m", "b/m"}, Routing: provider.Ordered, Affinity: provider.AffinitySession}
	if err := provider.SaveGroup(group); err != nil {
		t.Fatal(err)
	}
	s := New()
	first := `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`
	next := `{"model":"group/g","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"from a-key"},{"role":"user","content":"more"}]}`
	if code, body := postAs(t, s, "session", first); code != http.StatusOK || !strings.Contains(body, "from a-key") {
		t.Fatalf("first request: %d %s", code, body)
	}

	upstream.mu.Lock()
	upstream.failures = map[string]int{"a-key": http.StatusBadRequest, "b-key": http.StatusBadRequest}
	upstream.mu.Unlock()
	if code, _ := postAs(t, s, "session", next); code != http.StatusBadRequest {
		t.Fatalf("failed group request: %d, want 400", code)
	}

	group.Members = []string{"b/m", "a/m"}
	if err := provider.SaveGroup(group); err != nil {
		t.Fatal(err)
	}
	upstream.mu.Lock()
	upstream.failures = nil
	before := len(upstream.tried)
	upstream.mu.Unlock()
	if code, body := postAs(t, s, "session", next); code != http.StatusOK || !strings.Contains(body, "from b-key") {
		t.Fatalf("request after failed group: %d %s", code, body)
	}
	upstream.mu.Lock()
	got := append([]string(nil), upstream.tried[before:]...)
	upstream.mu.Unlock()
	if len(got) == 0 || got[0] != "b-key" {
		t.Fatalf("providers tried after failed group %v, want the new group order to lead", got)
	}
}
