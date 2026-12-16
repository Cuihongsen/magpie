package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// antigravity-menu.json sits beside providers.json. It lets a user give
// Antigravity's picker more than the app's built-in 32 entries, and choose
// which of magpie's models get the first places:
//
//	{"menuMax": 200, "pin": ["group/deepseek-v4-flash", "group/gpt-terra"]}
//
// menuMax is how many entries /v1/models?format=antigravity lists. The
// app's language server may still keep only its own number of them: watch
// ~/Library/Logs/Antigravity/language_server.log for
// "maximum placeholder limit" after a change. Until then the default is
// AntigravityMenuMax, the count the app is known to take.
// pin names models listed first, in that order, when the gateway's key
// serves them; the rest follow in the catalog's order. Without pin the
// catalog's order stands.
type antigravityMenuFile struct {
	MenuMax int      `json:"menuMax,omitempty"`
	Pin     []string `json:"pin,omitempty"`
}

func antigravityMenuPath() string {
	return filepath.Join(filepath.Dir(provider.Path()), "antigravity-menu.json")
}

// heldMenu is the file as last read, read again when it changes: by the
// user, another magpie, or a test's new HOME.
var heldMenu struct {
	sync.Mutex
	from string
	mod  time.Time
	f    antigravityMenuFile
}

func antigravityMenuNow() antigravityMenuFile {
	p := antigravityMenuPath()
	st, err := os.Stat(p)
	heldMenu.Lock()
	defer heldMenu.Unlock()
	if err == nil && p == heldMenu.from && st.ModTime().Equal(heldMenu.mod) {
		return heldMenu.f
	}
	f := antigravityMenuFile{}
	if err == nil {
		if b, e := os.ReadFile(p); e == nil {
			_ = json.Unmarshal(b, &f)
		}
	}
	heldMenu.from, heldMenu.mod, heldMenu.f = p, st.ModTime(), f
	return f
}

// antigravityMenuCap is how many entries the catalog lists: the file's
// menuMax, or AntigravityMenuMax when it says none. A cap above 512 is
// cut back: a gateway serves hundreds of models, and a runaway list is
// never useful to a picker.
func antigravityMenuCap() int {
	n := antigravityMenuNow().MenuMax
	if n < 1 {
		return AntigravityMenuMax
	}
	if n > 512 {
		return 512
	}
	return n
}

// antigravityPin is the user's first-choice model ids, fewer when a name
// isn't served by the key asking.
func antigravityPin(shown []provider.Entry) []int {
	pin := antigravityMenuNow().Pin
	if len(pin) == 0 {
		return nil
	}
	out := make([]int, 0, len(pin))
	for _, id := range pin {
		if i := slices.IndexFunc(shown, func(e provider.Entry) bool { return e.ID == id }); i >= 0 {
			out = append(out, i)
		}
	}
	return out
}
