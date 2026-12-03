package controller

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	fleetv1alpha1 "github.com/viallikavoo/fleet-rollout-controller/api/v1alpha1"
)

func TestDeadlineIsExportedAsATimestamp(t *testing.T) {
	deadline := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	ro := &fleetv1alpha1.Rollout{ObjectMeta: metav1.ObjectMeta{Namespace: "m", Name: "r"}}
	ro.Spec.Deadline = &metav1.Time{Time: deadline}

	recordMetrics(ro)
	if got := testutil.ToFloat64(deadlineGauge.WithLabelValues("m", "r")); got != float64(deadline.Unix()) {
		t.Errorf("deadline = %v, want %v", got, deadline.Unix())
	}

	before := testutil.CollectAndCount(deadlineGauge)
	ro.Spec.Deadline = nil
	recordMetrics(ro)
	if got := testutil.CollectAndCount(deadlineGauge); got != before-1 {
		t.Errorf("series = %d, want %d: no deadline, no series", got, before-1)
	}
}
