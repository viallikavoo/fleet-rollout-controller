/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"cmp"
	"context"
	"slices"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	fleetv1alpha1 "github.com/viallikavoo/fleet-rollout-controller/api/v1alpha1"
	"github.com/viallikavoo/fleet-rollout-controller/internal/rollout"
)

const (
	// staleAfter: no report from a cluster for this long means unreachable.
	staleAfter = 10 * time.Minute
	// recheck: staleness is about time, so look again without waiting for an event.
	recheck = 30 * time.Second
	// conditionComplete is set once every cluster runs the target, and never removed.
	conditionComplete = "Complete"
	// phaseUpgrading is reported by the cell once a cluster has begun its upgrade.
	phaseUpgrading = "Upgrading"
	// phaseFailed is reported by the cell when an upgrade it began did not finish well.
	phaseFailed = "Failed"
)

// RolloutReconciler reconciles a Rollout object
type RolloutReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	// APIReader reads straight from the API server, not the cache.
	// Used for the gate check before each assignment.
	APIReader client.Reader
}

// +kubebuilder:rbac:groups=fleet.example.com,resources=rollouts,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=fleet.example.com,resources=rollouts/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=fleet.example.com,resources=rollouts/finalizers,verbs=update
// +kubebuilder:rbac:groups=fleet.example.com,resources=fleetclusters,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=fleet.example.com,resources=fleetclusters/status,verbs=get

// Reconcile reads the rollout and its clusters, asks rollout.Plan what to do,
// and writes the result: versions on clusters, progress on the rollout.
func (r *RolloutReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var ro fleetv1alpha1.Rollout
	if err := r.Get(ctx, req.NamespacedName, &ro); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if meta.IsStatusConditionTrue(ro.Status.Conditions, conditionComplete) {
		recordMetrics(&ro, time.Now()) // from saved status, so it is there after a restart
		return ctrl.Result{}, nil
	}

	// One rollout at a time: only the oldest unfinished one acts.
	var all fleetv1alpha1.RolloutList
	if err := r.List(ctx, &all, client.InNamespace(req.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	// A waiting rollout is planned as if frozen: it shows its counts and assigns nothing.
	active := oldestUnfinished(all.Items)
	waiting := active != ro.Name
	if waiting {
		log.Info("waiting for another rollout", "rollout", ro.Name, "active", active)
	}

	var list fleetv1alpha1.FleetClusterList
	if err := r.List(ctx, &list, client.InNamespace(req.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	byName := make(map[string]*fleetv1alpha1.FleetCluster, len(list.Items))
	clusters := make([]rollout.Cluster, 0, len(list.Items))
	for i := range list.Items {
		c := &list.Items[i]
		byName[c.Name] = c
		var lastSeen, unhealthySince time.Time
		if c.Status.LastSeen != nil {
			lastSeen = c.Status.LastSeen.Time
		}
		if c.Status.UnhealthySince != nil {
			unhealthySince = c.Status.UnhealthySince.Time
		}
		clusters = append(clusters, rollout.Cluster{
			Name: c.Name, Ring: c.Spec.Ring,
			Desired: c.Spec.DesiredVersion, Observed: c.Status.ObservedVersion,
			Started:  c.Status.Phase == phaseUpgrading || c.Status.Phase == phaseFailed,
			LastSeen: lastSeen, UnhealthySince: unhealthySince,
		})
	}

	now := time.Now()
	d := rollout.Plan(rollout.Gate{
		Target: ro.Spec.TargetVersion, AllowedRing: ro.Spec.AllowedRing, Frozen: ro.Spec.Frozen || waiting,
		MaxInFlight: ro.Spec.MaxInFlight, FailureBudget: ro.Spec.FailureBudget,
		StaleAfter: staleAfter, FailAfter: ro.Spec.FailAfter.Duration, Halted: ro.Status.Halted,
	}, clusters, now)

	// A waiting rollout only shows its counts: it halts nothing and writes to no cluster.
	if waiting {
		ro.Status.Pending, ro.Status.Upgrading = d.Counts.Pending, d.Counts.Upgrading
		ro.Status.Done, ro.Status.Failed, ro.Status.Parked = d.Counts.Done, d.Counts.Failed, d.Counts.Parked
		if err := r.Status().Update(ctx, &ro); err != nil {
			return ctrl.Result{}, err
		}
		recordMetrics(&ro, now)
		return ctrl.Result{RequeueAfter: recheck}, nil
	}

	// Save progress and any halt first, so a failed cluster write cannot lose it.
	if d.Halted && !ro.Status.Halted {
		log.Info("halted", "rollout", ro.Name, "reason", d.Reason)
		ro.Status.HaltReason = d.Reason
	}
	ro.Status.Halted = d.Halted
	ro.Status.Pending, ro.Status.Upgrading = d.Counts.Pending, d.Counts.Upgrading
	ro.Status.Done, ro.Status.Failed, ro.Status.Parked = d.Counts.Done, d.Counts.Failed, d.Counts.Parked
	if n := len(clusters); n > 0 && int(d.Counts.Done) == n {
		meta.SetStatusCondition(&ro.Status.Conditions, metav1.Condition{
			Type: conditionComplete, Status: metav1.ConditionTrue, Reason: "AllClustersDone",
		})
		log.Info("complete", "rollout", ro.Name)
	}
	if err := r.Status().Update(ctx, &ro); err != nil {
		return ctrl.Result{}, err
	}
	recordMetrics(&ro, now) // only what was saved is exported

	for _, name := range d.Withdraw {
		c := byName[name]
		c.Spec.DesiredVersion = c.Status.ObservedVersion // back to what it runs
		if err := r.Update(ctx, c); err != nil {
			return ctrl.Result{}, err
		}
		log.Info("withdrawn", "rollout", ro.Name, "cluster", name)
	}
	for _, name := range d.Assign {
		// Fail closed: read the gate again before each cluster. If it changed, plan again.
		var latest fleetv1alpha1.Rollout
		if err := r.APIReader.Get(ctx, req.NamespacedName, &latest); err != nil {
			return ctrl.Result{}, client.IgnoreNotFound(err)
		}
		if latest.Generation != ro.Generation {
			log.Info("gate changed, planning again", "rollout", ro.Name)
			return ctrl.Result{RequeueAfter: time.Millisecond}, nil
		}
		c := byName[name]
		c.Spec.DesiredVersion = ro.Spec.TargetVersion
		if err := r.Update(ctx, c); err != nil {
			return ctrl.Result{}, err
		}
		log.Info("assigned", "rollout", ro.Name, "cluster", name, "version", ro.Spec.TargetVersion)
	}
	return ctrl.Result{RequeueAfter: recheck}, nil
}

// oldestUnfinished returns the name of the rollout whose turn it is.
func oldestUnfinished(rollouts []fleetv1alpha1.Rollout) string {
	open := slices.DeleteFunc(slices.Clone(rollouts), func(r fleetv1alpha1.Rollout) bool {
		return meta.IsStatusConditionTrue(r.Status.Conditions, conditionComplete)
	})
	if len(open) == 0 {
		return ""
	}
	return slices.MinFunc(open, func(a, b fleetv1alpha1.Rollout) int {
		return cmp.Or(a.CreationTimestamp.Compare(b.CreationTimestamp.Time), cmp.Compare(a.Name, b.Name))
	}).Name
}

// SetupWithManager sets up the controller with the Manager.
func (r *RolloutReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// A change on any cluster re-runs every rollout in its namespace.
	allRollouts := func(ctx context.Context, o client.Object) []reconcile.Request {
		var list fleetv1alpha1.RolloutList
		if err := r.List(ctx, &list, client.InNamespace(o.GetNamespace())); err != nil {
			return nil
		}
		reqs := make([]reconcile.Request, 0, len(list.Items))
		for i := range list.Items {
			reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&list.Items[i])})
		}
		return reqs
	}
	return ctrl.NewControllerManagedBy(mgr).
		For(&fleetv1alpha1.Rollout{}).
		Watches(&fleetv1alpha1.FleetCluster{}, handler.EnqueueRequestsFromMapFunc(allRollouts)).
		Named("rollout").
		Complete(r)
}
