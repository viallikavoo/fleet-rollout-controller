package controller

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/metrics"

	fleetv1alpha1 "github.com/viallikavoo/fleet-rollout-controller/api/v1alpha1"
)

// Every metric is labelled by the rollout's namespace and name.
var byRollout = []string{"namespace", "rollout"}

// Rollout metrics, served on /metrics next to the framework's own.
var (
	clustersGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_clusters", Help: "Clusters per phase in a rollout.",
	}, append(byRollout, "phase"))
	allowedRingGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_allowed_ring", Help: "Highest ring the gate allows.",
	}, byRollout)
	haltedGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_halted", Help: "1 when the rollout has halted.",
	}, byRollout)
	failureBudgetGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_failure_budget", Help: "Failures that halt the rollout.",
	}, byRollout)
	deadlineGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_seconds_to_deadline", Help: "Seconds until the deadline; negative when overdue.",
	}, byRollout)
)

func init() {
	metrics.Registry.MustRegister(clustersGauge, allowedRingGauge, haltedGauge, failureBudgetGauge, deadlineGauge)
}

// recordMetrics exports a rollout from its saved status, so the numbers are
// the same after a restart and for rollouts that are waiting or complete.
func recordMetrics(ro *fleetv1alpha1.Rollout, now time.Time) {
	ns, name, st := ro.Namespace, ro.Name, ro.Status
	for phase, n := range map[string]int32{
		"pending": st.Pending, "upgrading": st.Upgrading, "done": st.Done, "failed": st.Failed, "parked": st.Parked,
	} {
		clustersGauge.WithLabelValues(ns, name, phase).Set(float64(n))
	}
	allowedRingGauge.WithLabelValues(ns, name).Set(float64(ro.Spec.AllowedRing))
	failureBudgetGauge.WithLabelValues(ns, name).Set(float64(ro.Spec.FailureBudget))
	halted := 0.0
	if st.Halted {
		halted = 1
	}
	haltedGauge.WithLabelValues(ns, name).Set(halted)
	// No countdown without a deadline, or once the rollout is complete.
	if ro.Spec.Deadline == nil || meta.IsStatusConditionTrue(st.Conditions, conditionComplete) {
		deadlineGauge.DeleteLabelValues(ns, name)
		return
	}
	deadlineGauge.WithLabelValues(ns, name).Set(ro.Spec.Deadline.Sub(now).Seconds())
}
