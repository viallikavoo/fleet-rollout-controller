package controller

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	fleetv1alpha1 "github.com/viallikavoo/fleet-rollout-controller/api/v1alpha1"
)

func TestDeadlineCountdownEndsWhenComplete(t *testing.T) {
	now := time.Now()
	ro := &fleetv1alpha1.Rollout{ObjectMeta: metav1.ObjectMeta{Namespace: "m", Name: "r"}}
	ro.Spec.Deadline = &metav1.Time{Time: now.Add(time.Hour)}

	recordMetrics(ro, now)
	if got := testutil.ToFloat64(deadlineGauge.WithLabelValues("m", "r")); got != 3600 {
		t.Errorf("countdown = %v, want 3600", got)
	}

	before := testutil.CollectAndCount(deadlineGauge)
	ro.Status.Conditions = []metav1.Condition{{Type: conditionComplete, Status: metav1.ConditionTrue}}
	recordMetrics(ro, now)
	if got := testutil.CollectAndCount(deadlineGauge); got != before-1 {
		t.Errorf("series = %d, want %d: a complete rollout has no countdown", got, before-1)
	}
}
