// Package rollout holds the rollout rules. It makes no Kubernetes calls,
// so the rules can be tested with plain values.
package rollout

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

// Cluster is what the rules need to know about one cluster.
type Cluster struct {
	Name     string
	Ring     int32
	Desired  string    // version the controller has assigned
	Observed string    // version the cluster reports
	Started  bool      // the cluster has begun moving to Desired
	LastSeen time.Time // when it last reported

	UnhealthySince time.Time // zero while the cluster reports healthy
}

// Gate is the part of a Rollout that says how far it may go.
type Gate struct {
	Target        string
	Previous      string // version to return to on a halt; empty means no rollback
	AllowedRing   int32
	Frozen        bool
	MaxInFlight   int32
	FailureBudget int32
	StaleAfter    time.Duration // no report for this long means unreachable
	FailAfter     time.Duration // unhealthy for this long after starting means failed
	Halted        bool          // the rollout halted earlier; it stays halted
}

// Counts says how many clusters are in each state for this rollout.
type Counts struct {
	Pending, Upgrading, Done, Failed, Parked int32
}

// Decision is what the controller should do next.
type Decision struct {
	Assign   []string // give these clusters the target version
	Withdraw []string // take the target back: assigned but not started
	Rollback []string // on a halt: give these the previous version again
	Parked   []string // unreachable or unhealthy before their turn; skipped for now
	RingDone bool     // inside the gate all are done or parked, and the gate ring has one done
	Halted   bool
	Reason   string
	Counts   Counts
}

// Plan applies the rollout rules to the current state.
//
//   - Frozen or halted: nothing new starts.
//   - Failed means: started the upgrade and unhealthy for FailAfter or longer.
//     A failed cluster keeps its slot until it reports the target version.
//   - Failures reach the budget: halt, and withdraw what has not started.
//     With a previous version set, clusters that started go back to it,
//     within the in-flight limit.
//   - Only rings up to AllowedRing go, lower rings first.
//   - Never more than MaxInFlight clusters upgrade at once, whatever version
//     they are moving to. Within a ring, clusters go in name order.
//   - Unreachable or unhealthy before its turn: parked. Silent after
//     assignment: it keeps its slot and is never counted as done or as failed.
func Plan(g Gate, clusters []Cluster, now time.Time) Decision {
	var d Decision
	var waiting, notStarted, startedBusy, startedIdle []Cluster
	inFlight, inGate, doneInGate, doneAtGate := int32(0), int32(0), int32(0), int32(0)

	for _, c := range clusters {
		reachable := now.Sub(c.LastSeen) <= g.StaleAfter
		unhealthy := !c.UnhealthySince.IsZero()
		assigned := c.Desired == g.Target
		finished := c.Observed == g.Target
		begun := c.Started || (assigned && finished) // a cluster on the target has started

		if c.Ring <= g.AllowedRing {
			inGate++
		}
		before := inFlight
		switch {
		case assigned && begun && reachable && unhealthy && now.Sub(c.UnhealthySince) >= g.FailAfter:
			d.Counts.Failed++
			if !finished {
				inFlight++
			}
		case assigned && reachable && !unhealthy && finished:
			d.Counts.Done++
			if c.Ring <= g.AllowedRing {
				doneInGate++
			}
			if c.Ring == g.AllowedRing {
				doneAtGate++
			}
		case assigned:
			d.Counts.Upgrading++ // upgrading, silent, or unhealthy for less than FailAfter
			inFlight++
		case c.Desired != c.Observed:
			inFlight++ // still moving to another version; leave it alone
			d.Counts.Pending++
		case c.Ring > g.AllowedRing:
			d.Counts.Pending++ // not its turn
		case !reachable || unhealthy:
			d.Counts.Parked++
			d.Parked = append(d.Parked, c.Name)
		default:
			d.Counts.Pending++
			waiting = append(waiting, c)
		}

		// For a halt: who has not started, who already holds a slot, who is settled.
		switch {
		case !assigned:
		case !begun:
			notStarted = append(notStarted, c)
		case inFlight > before:
			startedBusy = append(startedBusy, c)
		default:
			startedIdle = append(startedIdle, c)
		}
	}

	// The gate ring itself must give evidence: at least one of its clusters is done.
	d.RingDone = doneAtGate > 0 && doneInGate+d.Counts.Parked == inGate

	if g.Halted || d.Counts.Failed >= g.FailureBudget {
		return halt(d, g, notStarted, startedBusy, startedIdle, inFlight)
	}
	if g.Frozen {
		return d
	}

	d.Assign = next(waiting, g.MaxInFlight-inFlight)
	return d
}

// next picks up to free waiting clusters: lowest ring first, then by name.
func next(waiting []Cluster, free int32) []string {
	slices.SortFunc(waiting, func(a, b Cluster) int {
		return cmp.Or(cmp.Compare(a.Ring, b.Ring), cmp.Compare(a.Name, b.Name))
	})
	var names []string
	for _, c := range waiting {
		if int32(len(names)) >= free {
			break
		}
		names = append(names, c.Name)
	}
	return names
}

// halt stops the rollout: unstarted assignments are withdrawn, and with a
// previous version set, started clusters go back to it. Rolling back is a
// change too, so it keeps to the in-flight limit: clusters that already hold a
// slot go back at once; the others follow as slots free up.
func halt(d Decision, g Gate, notStarted, busy, idle []Cluster, inFlight int32) Decision {
	d.Halted = true
	d.Reason = fmt.Sprintf("%d failed, budget %d", d.Counts.Failed, g.FailureBudget)
	for _, c := range notStarted {
		d.Withdraw = append(d.Withdraw, c.Name)
	}
	if g.Previous == "" {
		return d
	}
	for _, c := range busy {
		d.Rollback = append(d.Rollback, c.Name)
	}
	for _, c := range idle {
		if inFlight >= g.MaxInFlight {
			break
		}
		d.Rollback = append(d.Rollback, c.Name)
		inFlight++
	}
	return d
}
