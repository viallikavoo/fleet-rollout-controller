package rollout

import (
	"reflect"
	"testing"
)

const (
	oldV = "1.4.2"
	newV = "1.5.0"
)

// c builds a cluster that still runs the old version.
func c(name string, ring int32) Cluster {
	return Cluster{Name: name, Ring: ring, Desired: oldV, Observed: oldV}
}

func TestPlan(t *testing.T) {
	inFlight := Cluster{Name: "a", Ring: 0, Desired: newV, Observed: oldV}
	done := Cluster{Name: "a", Ring: 0, Desired: newV, Observed: newV}

	tests := []struct {
		name     string
		gate     Gate
		clusters []Cluster
		want     []string
	}{
		{
			name:     "only rings up to the gate are assigned",
			gate:     Gate{Target: newV, AllowedRing: 0, MaxInFlight: 5},
			clusters: []Cluster{c("a", 0), c("b", 1), c("c", 2)},
			want:     []string{"a"},
		},
		{
			name:     "raising the gate lets the next ring go",
			gate:     Gate{Target: newV, AllowedRing: 1, MaxInFlight: 5},
			clusters: []Cluster{done, c("b", 1), c("c", 2)},
			want:     []string{"b"},
		},
		{
			name:     "one at a time: nothing starts while one is in flight",
			gate:     Gate{Target: newV, AllowedRing: 1, MaxInFlight: 1},
			clusters: []Cluster{inFlight, c("b", 1)},
			want:     nil,
		},
		{
			name:     "the limit counts clusters already in flight",
			gate:     Gate{Target: newV, AllowedRing: 1, MaxInFlight: 2},
			clusters: []Cluster{inFlight, c("b", 1), c("c", 1)},
			want:     []string{"b"},
		},
		{
			name:     "a cluster busy with an earlier change counts toward the limit",
			gate:     Gate{Target: newV, AllowedRing: 1, MaxInFlight: 1},
			clusters: []Cluster{{Name: "z", Ring: 3, Desired: "1.4.9", Observed: oldV}, c("b", 1)},
			want:     nil,
		},
		{
			name:     "a cluster moving away from the target counts toward the limit",
			gate:     Gate{Target: newV, AllowedRing: 1, MaxInFlight: 1},
			clusters: []Cluster{{Name: "a", Ring: 0, Desired: oldV, Observed: newV}, c("b", 1)},
			want:     nil,
		},
		{
			name:     "lower rings go first, then by name",
			gate:     Gate{Target: newV, AllowedRing: 1, MaxInFlight: 2},
			clusters: []Cluster{c("z", 1), c("b", 0), c("a", 1)},
			want:     []string{"b", "a"},
		},
		{
			name:     "a frozen gate starts nothing",
			gate:     Gate{Target: newV, AllowedRing: 3, MaxInFlight: 5, Frozen: true},
			clusters: []Cluster{c("a", 0), c("b", 1)},
			want:     nil,
		},
		{
			name:     "nothing to do when every allowed cluster is done",
			gate:     Gate{Target: newV, AllowedRing: 0, MaxInFlight: 1},
			clusters: []Cluster{done, c("b", 1)},
			want:     nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Plan(tt.gate, tt.clusters)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Plan() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlanIsRepeatable(t *testing.T) {
	gate := Gate{Target: newV, AllowedRing: 0, MaxInFlight: 1}
	clusters := []Cluster{c("a", 0)}

	first := Plan(gate, clusters)
	clusters[0].Desired = newV // the controller applied the plan
	second := Plan(gate, clusters)

	if len(first) != 1 || len(second) != 0 {
		t.Errorf("first = %v, second = %v; want one assignment, then none", first, second)
	}
}
