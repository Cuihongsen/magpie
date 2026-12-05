package gateway

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/yetone/magpie/internal/beat"
	"github.com/yetone/magpie/internal/filememo"
)

// listensAt is whether a listener at a is where to says: the same host and
// port, 0.0.0.0 and [::] alike (a dual-stack socket on every interface
// reads back as [::]), and any port when to asks for port 0.
func listensAt(a net.Addr, to string) bool {
	if ta, ok := a.(*net.TCPAddr); ok {
		if h, p, err := net.SplitHostPort(to); err == nil && p == "0" {
			to = net.JoinHostPort(h, strconv.Itoa(ta.Port))
		}
	}
	return sameAddr(a, to)
}

// followSavedAddr moves the gateway to where settings say it listens when
// they change outside this process, until ctx ends: Share on local network
// turned off in another magpie (the app while a service serves, the
// `magpie web` page, the tray's window) or in settings.json by hand left
// it on every interface until it was restarted (rael_tao on X). The
// process that changes the setting moves it at once when it serves
// (gui's settings/lan); this one follows on the change, or on the next
// look when changes can't be watched.
func (s *Server) followSavedAddr(ctx context.Context) {
	failed := ""
	for ctx.Err() == nil {
		written := filememo.Written()
		every := filememo.OthersEvery()
		if !s.notAccepting.Load() {
			s.lnMu.Lock()
			ln, pending := s.ln, s.lnPending != nil
			s.lnMu.Unlock()
			to, readErr := currentListenAddr()
			if readErr != nil {
				if !errors.Is(readErr, os.ErrNotExist) {
					every = min(every, time.Second)
				}
			} else if !pending && (ln == nil || listensAt(ln.Addr(), to)) {
				failed = ""
			} else if err := s.Relisten(); err != nil {
				// said once a place, not on every look while it stays taken
				if failed != to {
					log.Printf("gateway: can't move to %s as settings say: %v", to, err)
				}
				failed = to
				if pending || addrInUse(err) {
					every = min(every, time.Second)
				}
			} else {
				failed = ""
				log.Printf("gateway: listening on %s, as settings say now", to)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-beat.Next(every):
		case <-written:
		}
	}
}
