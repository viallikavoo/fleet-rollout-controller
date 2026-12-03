package rollout

import (
	"reflect"
	"testing"
	"time"
)

const (
	oldV = "1.4.2"
	newV = "1.5.0"

	oneFailed  = "1 failed, budget 1"
	noneFailed = "0 failed, budget 1"
)

var now = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

// Cluster states used in the tests. All are fresh and healthy unless named otherwise.
// The gate fails a cluster after 10 minutes unhealthy.
func waiting(name string, ring int32) Cluster {
	return Cluster{Name: name, Ring: ring, Desired: oldV, Observed: oldV, LastSeen: now}
}

func assigned(name string, ring int32) Cluster { // assigned, not started
	c := waiting(name, ring)
	c.Desired = newV
	return c
}

func upgrading(name string, ring int32) Cluster {
	c := assigned(name, ring)
	c.Started = true
	return c
}

func done(name string, ring int32) Cluster {
	c := upgrading(name, ring)
	c.Observed = newV
	return c
}

func unhealthyFor(c Cluster, d time.Duration) Cluster {
	c.UnhealthySince = now.Add(-d)
	return c
}

func failed(name string, ring int32) Cluster { // started, unhealthy past the limit
	return unhealthyFor(upgrading(name, ring), time.Hour)
}

func silent(c Cluster) Cluster { // no report for an hour
	c.LastSeen = now.Add(-time.Hour)
	return c
}

func gate(allowedRing, maxInFlight int32) Gate {
	return Gate{Target: newV, AllowedRing: allowedRing, MaxInFlight: maxInFlight,
		FailureBudget: 1, StaleAfter: 10 * time.Minute, FailAfter: 10 * time.Minute}
}

func TestPlan(t *testing.T) {
	frozen := gate(3, 5)
	frozen.Frozen = true
	halted := gate(1, 1)
	halted.Halted = true
	budget2 := gate(1, 1)
	budget2.FailureBudget = 2
	withPrevious := gate(1, 3)
	withPrevious.Previous = oldV

	tests := []struct {
		name     string
		gate     Gate
		clusters []Cluster
		want     Decision
	}{
		{
			name:     "only rings up to the gate are assigned",
			gate:     gate(0, 5),
			clusters: []Cluster{waiting("a", 0), waiting("b", 1), waiting("c", 2)},
			want:     Decision{Assign: []string{"a"}},
		},
		{
			name:     "raising the gate lets the next ring go",
			gate:     gate(1, 5),
			clusters: []Cluster{done("a", 0), waiting("b", 1), waiting("c", 2)},
			want:     Decision{Assign: []string{"b"}},
		},
		{
			name:     "one at a time: nothing starts while one is upgrading",
			gate:     gate(1, 1),
			clusters: []Cluster{upgrading("a", 0), waiting("b", 1)},
			want:     Decision{},
		},
		{
			name:     "the limit counts clusters already in flight",
			gate:     gate(1, 2),
			clusters: []Cluster{upgrading("a", 0), waiting("b", 1), waiting("c", 1)},
			want:     Decision{Assign: []string{"b"}},
		},
		{
			name: "a cluster still moving to another version counts toward the limit",
			gate: gate(1, 1),
			clusters: []Cluster{
				{Name: "z", Ring: 3, Desired: "1.4.9", Observed: oldV, LastSeen: now},
				waiting("b", 1),
			},
			want: Decision{},
		},
		{
			name: "a cluster moving away from the target counts toward the limit",
			gate: gate(1, 1),
			clusters: []Cluster{
				{Name: "a", Ring: 0, Desired: oldV, Observed: newV, LastSeen: now},
				waiting("b", 1),
			},
			want: Decision{},
		},
		{
			name:     "lower rings go first, then by name",
			gate:     gate(1, 2),
			clusters: []Cluster{waiting("z", 1), waiting("b", 0), waiting("a", 1)},
			want:     Decision{Assign: []string{"b", "a"}},
		},
		{
			name:     "a frozen gate starts nothing",
			gate:     frozen,
			clusters: []Cluster{waiting("a", 0), waiting("b", 1)},
			want:     Decision{},
		},
		{
			name:     "a failure at the budget halts and withdraws what has not started",
			gate:     gate(1, 3),
			clusters: []Cluster{failed("a", 0), assigned("b", 1), upgrading("c", 1), waiting("d", 1)},
			want:     Decision{Halted: true, Reason: oneFailed, Withdraw: []string{"b"}},
		},
		{
			name:     "unhealthy for less than the limit is not a failure and keeps its slot",
			gate:     gate(1, 1),
			clusters: []Cluster{unhealthyFor(upgrading("a", 0), time.Minute), waiting("b", 1)},
			want:     Decision{},
		},
		{
			name:     "a failed cluster that has not finished keeps its slot",
			gate:     budget2,
			clusters: []Cluster{failed("a", 0), waiting("b", 1)},
			want:     Decision{},
		},
		{
			name:     "unhealthy before starting is not a failure, and a halt withdraws it",
			gate:     gate(1, 3),
			clusters: []Cluster{unhealthyFor(assigned("a", 0), time.Hour), failed("b", 1)},
			want:     Decision{Halted: true, Reason: oneFailed, Withdraw: []string{"a"}},
		},
		{
			name:     "unhealthy before its turn is parked and the ring continues",
			gate:     gate(1, 1),
			clusters: []Cluster{unhealthyFor(waiting("a", 1), time.Hour), waiting("b", 1)},
			want:     Decision{Parked: []string{"a"}, Assign: []string{"b"}},
		},
		{
			name:     "with a previous version, a halt sends started clusters back to it",
			gate:     withPrevious,
			clusters: []Cluster{done("a", 0), failed("b", 1), assigned("c", 1), waiting("d", 1)},
			want: Decision{Halted: true, Reason: oneFailed,
				Withdraw: []string{"c"}, Rollback: []string{"b", "a"}}, // b still holds a slot, so it goes first
		},
		{
			name:     "a finished cluster that stays unhealthy is a failure, whatever its phase",
			gate:     gate(1, 1),
			clusters: []Cluster{unhealthyFor(Cluster{Name: "a", Desired: newV, Observed: newV, LastSeen: now}, time.Hour)},
			want:     Decision{Halted: true, Reason: oneFailed},
		},
		{
			name:     "rollback keeps to the in-flight limit: finished clusters wait for a slot",
			gate:     func() Gate { g := gate(1, 1); g.Previous = oldV; return g }(),
			clusters: []Cluster{done("a", 0), done("b", 1), failed("c", 1)},
			want:     Decision{Halted: true, Reason: oneFailed, Rollback: []string{"c"}},
		},
		{
			name:     "a silent cluster on the target already holds its slot and goes back at once",
			gate:     func() Gate { g := gate(1, 1); g.Previous = oldV; g.Halted = true; return g }(),
			clusters: []Cluster{silent(done("a", 0)), done("b", 1)},
			want:     Decision{Halted: true, Reason: noneFailed, Rollback: []string{"a"}},
		},
		{
			name: "rollback continues once the first cluster is back",
			gate: func() Gate { g := gate(1, 1); g.Previous = oldV; g.Halted = true; return g }(),
			clusters: []Cluster{done("a", 0), done("b", 1),
				{Name: "c", Ring: 1, Desired: oldV, Observed: oldV, LastSeen: now}},
			want: Decision{Halted: true, Reason: noneFailed, Rollback: []string{"a"}},
		},
		{
			name:     "a halted rollout stays halted even when nothing is failing now",
			gate:     halted,
			clusters: []Cluster{done("a", 0), waiting("b", 1)},
			want:     Decision{Halted: true, Reason: noneFailed},
		},
		{
			name:     "unreachable before its turn is parked and the ring continues",
			gate:     gate(1, 1),
			clusters: []Cluster{silent(waiting("a", 1)), waiting("b", 1)},
			want:     Decision{Parked: []string{"a"}, Assign: []string{"b"}},
		},
		{
			name:     "a parked cluster that returns is assigned",
			gate:     gate(1, 1),
			clusters: []Cluster{waiting("a", 1), done("b", 1)},
			want:     Decision{Assign: []string{"a"}},
		},
		{
			name:     "silent after assignment keeps its slot and is not a failure",
			gate:     gate(1, 1),
			clusters: []Cluster{silent(upgrading("a", 0)), waiting("b", 1)},
			want:     Decision{},
		},
		{
			name:     "a stale report of the new version does not count as done",
			gate:     gate(1, 1),
			clusters: []Cluster{silent(done("a", 0)), waiting("b", 1)},
			want:     Decision{},
		},
		{
			name:     "after a halt a returning cluster gets nothing new",
			gate:     halted,
			clusters: []Cluster{waiting("a", 1)},
			want:     Decision{Halted: true, Reason: noneFailed},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Plan(tt.gate, tt.clusters, now)
			got.Counts, got.RingDone = Counts{}, false // checked in their own tests
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Plan() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPlanIsRepeatable(t *testing.T) {
	g := gate(0, 1)
	clusters := []Cluster{waiting("a", 0)}

	first := Plan(g, clusters, now)
	clusters[0].Desired = newV // the controller applied the plan
	second := Plan(g, clusters, now)

	if len(first.Assign) != 1 || len(second.Assign) != 0 {
		t.Errorf("first = %v, second = %v; want one assignment, then none", first.Assign, second.Assign)
	}
}

func TestPlanCounts(t *testing.T) {
	clusters := []Cluster{
		done("a", 0), upgrading("b", 1), silent(waiting("c", 1)), waiting("d", 1), waiting("e", 2),
	}
	got := Plan(gate(1, 1), clusters, now).Counts
	want := Counts{Done: 1, Upgrading: 1, Parked: 1, Pending: 2}
	if got != want {
		t.Errorf("Counts = %+v, want %+v", got, want)
	}
}

func TestPlanRingDone(t *testing.T) {
	tests := []struct {
		name     string
		clusters []Cluster
		want     bool
	}{
		{"all done", []Cluster{done("a", 0), done("b", 1), waiting("c", 2)}, true},
		{"parked clusters do not hold the ring back", []Cluster{done("a", 1), silent(waiting("b", 1))}, true},
		{"one still upgrading", []Cluster{done("a", 0), upgrading("b", 1)}, false},
		{"stale health does not count", []Cluster{done("a", 0), silent(done("b", 1))}, false},
		{"a parked gate ring gives no evidence, even when lower rings are done",
			[]Cluster{done("a", 0), silent(waiting("b", 1))}, false},
		{"a ring that is all parked gives no evidence", []Cluster{silent(waiting("a", 0))}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Plan(gate(1, 1), tt.clusters, now).RingDone; got != tt.want {
				t.Errorf("RingDone = %v, want %v", got, tt.want)
			}
		})
	}
}
