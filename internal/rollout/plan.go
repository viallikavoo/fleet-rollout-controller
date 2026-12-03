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
	Healthy  bool      // the cluster's own health report
	LastSeen time.Time // when it last reported
}

// Gate is the part of a Rollout that says how far it may go.
type Gate struct {
	Target        string
	AllowedRing   int32
	Frozen        bool
	MaxInFlight   int32
	FailureBudget int32
	StaleAfter    time.Duration // no report for this long means unreachable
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
	Parked   []string // unreachable before their turn; skipped for now
	Halted   bool
	Reason   string
	Counts   Counts
}

// Plan applies the rollout rules to the current state.
//
//   - Frozen or halted: nothing new starts.
//   - Failures reach the budget: halt, and withdraw what has not started.
//   - Only rings up to AllowedRing go, lower rings first.
//   - Never more than MaxInFlight clusters upgrade at once, whatever version
//     they are moving to. Within a ring, clusters go in name order.
//   - Unreachable before its turn: parked. Silent after assignment: it keeps
//     its slot and is never counted as done or as failed.
func Plan(g Gate, clusters []Cluster, now time.Time) Decision {
	var d Decision
	var waiting, notStarted []Cluster
	inFlight := int32(0)

	for _, c := range clusters {
		reachable := now.Sub(c.LastSeen) <= g.StaleAfter
		assigned := c.Desired == g.Target

		switch {
		case assigned && reachable && !c.Healthy:
			d.Counts.Failed++
		case assigned && reachable && c.Observed == g.Target:
			d.Counts.Done++
		case assigned:
			d.Counts.Upgrading++ // upgrading, or silent
			inFlight++
			if !c.Started {
				notStarted = append(notStarted, c)
			}
		case c.Desired != c.Observed:
			inFlight++ // still moving to another version; leave it alone
			d.Counts.Pending++
		case c.Ring > g.AllowedRing:
			d.Counts.Pending++ // not its turn
		case !reachable:
			d.Counts.Parked++
			d.Parked = append(d.Parked, c.Name)
		default:
			d.Counts.Pending++
			waiting = append(waiting, c)
		}
	}

	if g.Halted || d.Counts.Failed >= g.FailureBudget {
		d.Halted = true
		d.Reason = fmt.Sprintf("%d failed, budget %d", d.Counts.Failed, g.FailureBudget)
		for _, c := range notStarted {
			d.Withdraw = append(d.Withdraw, c.Name)
		}
		return d
	}
	if g.Frozen {
		return d
	}

	slices.SortFunc(waiting, func(a, b Cluster) int {
		return cmp.Or(cmp.Compare(a.Ring, b.Ring), cmp.Compare(a.Name, b.Name))
	})
	for _, c := range waiting {
		if inFlight >= g.MaxInFlight {
			break
		}
		d.Assign = append(d.Assign, c.Name)
		inFlight++
	}
	return d
}
