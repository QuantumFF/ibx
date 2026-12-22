package run

import (
	"os"
	"path"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/rejoin"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func (r *remoteRun) here(pool []remote.Machine, m remote.Machine, h helper.Helper, held *reserved) (int, error) {
	starting := false
	defer func() {
		if !starting {
			held.release()
		}
	}()
	if r.req.Sandboxed {
		r.entry.Kind = runlog.KindLocal
		return 0, handBack(r.req, "the Chooser chose this computer, the Sender")
	}
	if r.othersUnreachable {
		why := "no other Machine is reachable"
		if r.copyFailedOn != "" {
			why = "the copy to " + r.copyFailedOn + " failed and " + why
		}
		report.Say(why + ", so this command runs on this computer, in the real Checkout; the next command tries the other Machines again")
	}
	target, err := r.target(m, h)
	if err != nil {
		return 0, err
	}
	files, err := checkoutsync.Fingerprint(target)
	if err != nil {
		return 0, err
	}
	id := r.entry.Run
	if err := rejoin.Remember(r.req.Dirs.State, r.same, rejoin.Record{Run: id, Machine: m.Name, Files: files}); err != nil {
		return 0, err
	}
	if terminal.Is(os.Stdin) {
		defer stopOnInterrupt(h, id)()
	}
	held.end()
	starting = true
	step := time.Now()
	result, err := h.Start(helper.Request{
		Run:     id,
		Dir:     path.Join(r.checkout.Root, r.checkout.Subfolder),
		Command: r.req.Command,
		InPlace: true,
		Secrets: r.secrets,
		Helpers: r.req.Dirs.Helpers,
		From:    r.entry.Sender,
		Reason:  r.entry.Reason,

		Repeatable: r.repeatable,
	}, r.stdout, r.stderr)
	r.entry.Timing.Command = runlog.Since(step)
	if err != nil {
		return 0, err
	}
	if result.Ending == helper.Moved {
		return r.moved(pool, m, h, target, result)
	}
	return r.finish(m, target, result)
}
