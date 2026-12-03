// Package rollout holds the rollout rules. It makes no Kubernetes calls,
// so the rules can be tested with plain values.
package rollout

import (
	"cmp"
	"slices"
)

// Cluster is what the rules need to know about one cluster.
type Cluster struct {
	Name     string
	Ring     int32
	Desired  string // version the controller has assigned
	Observed string // version the cluster reports
}

// Gate is the part of a Rollout that says how far it may go.
type Gate struct {
	Target      string
	AllowedRing int32
	Frozen      bool
	MaxInFlight int32
}

// Plan returns the clusters to assign the target version to next.
//
// Rules: a frozen gate starts nothing; only rings up to AllowedRing may go;
// lower rings go first, then by name; never more than MaxInFlight clusters
// upgrade at once, whatever version they are moving to.
func Plan(g Gate, clusters []Cluster) []string {
	if g.Frozen {
		return nil
	}

	inFlight := int32(0)
	var waiting []Cluster
	for _, c := range clusters {
		switch {
		case c.Desired != c.Observed:
			inFlight++ // still moving, to this version or another
		case c.Observed == g.Target:
			// done
		case c.Ring <= g.AllowedRing:
			waiting = append(waiting, c)
		}
	}

	slices.SortFunc(waiting, func(a, b Cluster) int {
		return cmp.Or(cmp.Compare(a.Ring, b.Ring), cmp.Compare(a.Name, b.Name))
	})

	var assign []string
	for _, c := range waiting {
		if inFlight >= g.MaxInFlight {
			break
		}
		assign = append(assign, c.Name)
		inFlight++
	}
	return assign
}
