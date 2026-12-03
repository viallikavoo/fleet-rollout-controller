package controller

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/metrics"

	fleetv1alpha1 "github.com/viallikavoo/fleet-rollout-controller/api/v1alpha1"
	"github.com/viallikavoo/fleet-rollout-controller/internal/rollout"
)

const byRollout = "rollout" // label on every metric

// Rollout metrics, served on /metrics next to the framework's own.
var (
	clustersGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_clusters", Help: "Clusters per phase in a rollout.",
	}, []string{byRollout, "phase"})
	allowedRingGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_allowed_ring", Help: "Highest ring the gate allows.",
	}, []string{byRollout})
	haltedGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_halted", Help: "1 when the rollout has halted.",
	}, []string{byRollout})
	failureBudgetGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_failure_budget", Help: "Failures that halt the rollout.",
	}, []string{byRollout})
	deadlineGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fleet_rollout_seconds_to_deadline", Help: "Seconds until the deadline; negative when overdue.",
	}, []string{byRollout})
)

func init() {
	metrics.Registry.MustRegister(clustersGauge, allowedRingGauge, haltedGauge, failureBudgetGauge, deadlineGauge)
}

func recordMetrics(ro *fleetv1alpha1.Rollout, d rollout.Decision, now time.Time) {
	for phase, n := range map[string]int32{
		"pending": d.Counts.Pending, "upgrading": d.Counts.Upgrading, "done": d.Counts.Done,
		"failed": d.Counts.Failed, "parked": d.Counts.Parked,
	} {
		clustersGauge.WithLabelValues(ro.Name, phase).Set(float64(n))
	}
	allowedRingGauge.WithLabelValues(ro.Name).Set(float64(ro.Spec.AllowedRing))
	failureBudgetGauge.WithLabelValues(ro.Name).Set(float64(ro.Spec.FailureBudget))
	halted := 0.0
	if d.Halted {
		halted = 1
	}
	haltedGauge.WithLabelValues(ro.Name).Set(halted)
	if ro.Spec.Deadline != nil {
		deadlineGauge.WithLabelValues(ro.Name).Set(ro.Spec.Deadline.Sub(now).Seconds())
	}
}
