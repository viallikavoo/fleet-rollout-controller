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
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	clocktesting "k8s.io/utils/clock/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/prometheus/client_golang/prometheus/testutil"

	fleetv1alpha1 "github.com/viallikavoo/fleet-rollout-controller/api/v1alpha1"
)

var _ = Describe("Rollout Controller", func() {
	const oldV, newV = "1.4.2", "1.5.0"
	ctx := context.Background()
	var ns string

	// cluster creates a healthy, fresh cluster on the old version.
	cluster := func(name string, ring int32) *fleetv1alpha1.FleetCluster {
		c := &fleetv1alpha1.FleetCluster{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec:       fleetv1alpha1.FleetClusterSpec{Site: "dc1", Provider: "onprem", Ring: ring, DesiredVersion: oldV},
		}
		Expect(k8sClient.Create(ctx, c)).To(Succeed())
		c.Status = fleetv1alpha1.FleetClusterStatus{ObservedVersion: oldV, LastSeen: &metav1.Time{Time: time.Now()}}
		Expect(k8sClient.Status().Update(ctx, c)).To(Succeed())
		return c
	}
	newRollout := func(name string, allowedRing int32) {
		Expect(k8sClient.Create(ctx, &fleetv1alpha1.Rollout{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec:       fleetv1alpha1.RolloutSpec{TargetVersion: newV, AllowedRing: allowedRing},
		})).To(Succeed())
	}
	run := func(name string) fleetv1alpha1.Rollout {
		r := &RolloutReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), APIReader: k8sClient}
		key := types.NamespacedName{Name: name, Namespace: ns}
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
		var ro fleetv1alpha1.Rollout
		Expect(k8sClient.Get(ctx, key, &ro)).To(Succeed())
		return ro
	}
	desired := func(name string) string {
		var c fleetv1alpha1.FleetCluster
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &c)).To(Succeed())
		return c.Spec.DesiredVersion
	}

	BeforeEach(func() {
		n := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "t-"}}
		Expect(k8sClient.Create(ctx, n)).To(Succeed())
		ns = n.Name
	})

	It("assigns one cluster inside the gate and records the counts", func() {
		cluster("a", 0)
		cluster("b", 0)
		cluster("c", 1)
		newRollout("r1", 0)

		ro := run("r1")
		Expect(desired("a")).To(Equal(newV))
		Expect(desired("b")).To(Equal(oldV)) // one at a time
		Expect(desired("c")).To(Equal(oldV)) // outside the gate
		Expect(ro.Status.Pending).To(Equal(int32(3)))
		Expect(testutil.ToFloat64(clustersGauge.WithLabelValues(ns, "r1", "pending"))).To(Equal(3.0))
	})

	It("halts on a failure and withdraws what has not started", func() {
		a := cluster("a", 0)
		b := cluster("b", 0)
		newRollout("r1", 0)
		for _, c := range []*fleetv1alpha1.FleetCluster{a, b} {
			c.Spec.DesiredVersion = newV
			Expect(k8sClient.Update(ctx, c)).To(Succeed())
		}
		a.Status.Phase = phaseFailed // it started, and has been unhealthy for longer than failAfter
		a.Status.UnhealthySince = &metav1.Time{Time: time.Now().Add(-time.Hour)}
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())

		ro := run("r1")
		Expect(ro.Status.Halted).To(BeTrue())
		Expect(testutil.ToFloat64(haltedGauge.WithLabelValues(ns, "r1"))).To(Equal(1.0))
		Expect(ro.Status.HaltReason).To(Equal("1 failed, budget 1"))
		Expect(desired("b")).To(Equal(oldV))
	})

	It("lets only the oldest unfinished rollout act, then marks it complete", func() {
		a := cluster("a", 0)
		newRollout("r1", 0)
		time.Sleep(1100 * time.Millisecond) // creation time has one-second precision
		newRollout("r2", 0)

		waiting := &RolloutReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), APIReader: k8sClient}
		res, err := waiting.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: "r2", Namespace: ns}})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.RequeueAfter).To(BeNumerically(">", 0)) // it looks again without an event
		var r2 fleetv1alpha1.Rollout
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "r2", Namespace: ns}, &r2)).To(Succeed())
		Expect(r2.Status.Pending).To(Equal(int32(1))) // a waiting rollout still shows its counts
		Expect(testutil.ToFloat64(clustersGauge.WithLabelValues(ns, "r2", "pending"))).To(Equal(1.0))
		Expect(desired("a")).To(Equal(oldV))
		run("r1")
		Expect(desired("a")).To(Equal(newV))

		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "a", Namespace: ns}, a)).To(Succeed())
		a.Status.ObservedVersion = newV
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		ro := run("r1") // done: the soak starts
		Expect(ro.Status.Done).To(Equal(int32(1)))
		Expect(ro.Status.Conditions).To(BeEmpty())
		ro = run("r1") // the last ring has soaked: complete
		Expect(ro.Status.Conditions).To(HaveLen(1))
	})
	It("lets a waiting rollout change nothing, even with the same target", func() {
		a := cluster("a", 0)
		b := cluster("b", 0)
		newRollout("r1", 0)
		time.Sleep(1100 * time.Millisecond) // creation time has one-second precision
		past := metav1.Time{Time: time.Now().Add(-time.Hour)}
		Expect(k8sClient.Create(ctx, &fleetv1alpha1.Rollout{ // same target, waiting behind r1, deadline passed
			ObjectMeta: metav1.ObjectMeta{Name: "r2", Namespace: ns},
			Spec:       fleetv1alpha1.RolloutSpec{TargetVersion: newV, Deadline: &past},
		})).To(Succeed())
		for _, c := range []*fleetv1alpha1.FleetCluster{a, b} {
			c.Spec.DesiredVersion = newV
			Expect(k8sClient.Update(ctx, c)).To(Succeed())
		}
		a.Status.Phase = phaseFailed // r1's cluster failed; b is assigned but not started
		a.Status.UnhealthySince = &metav1.Time{Time: time.Now().Add(-time.Hour)}
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())

		ro := run("r2")
		Expect(ro.Status.Halted).To(BeFalse())
		Expect(desired("b")).To(Equal(newV))   // not withdrawn by the waiting rollout
		Expect(ro.Status.Overdue).To(BeTrue()) // a waiting rollout still shows a missed deadline
	})

	It("lets the next rollout go after a halt, so a fix can ship", func() {
		a := cluster("a", 0)
		b := cluster("b", 0)
		Expect(k8sClient.Create(ctx, &fleetv1alpha1.Rollout{ // an add-on change that can be rolled back
			ObjectMeta: metav1.ObjectMeta{Name: "r1", Namespace: ns},
			Spec:       fleetv1alpha1.RolloutSpec{TargetVersion: newV, PreviousVersion: oldV},
		})).To(Succeed())
		a.Spec.DesiredVersion = newV
		Expect(k8sClient.Update(ctx, a)).To(Succeed())
		a.Status.Phase = phaseFailed // the bad version broke a
		a.Status.UnhealthySince = &metav1.Time{Time: time.Now().Add(-time.Hour)}
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		Expect(run("r1").Status.Halted).To(BeTrue())
		Expect(desired("a")).To(Equal(oldV)) // rolled back

		time.Sleep(1100 * time.Millisecond) // creation time has one-second precision
		Expect(k8sClient.Create(ctx, &fleetv1alpha1.Rollout{
			ObjectMeta: metav1.ObjectMeta{Name: "r2", Namespace: ns},
			Spec:       fleetv1alpha1.RolloutSpec{TargetVersion: "1.5.1"},
		})).To(Succeed())
		ro := run("r2")
		Expect(ro.Status.Halted).To(BeFalse())
		Expect(desired(b.Name)).To(Equal("1.5.1")) // the fix is assigned although r1 is still halted
	})

	It("starts the soak again after a gap in which nobody watched", func() {
		a := cluster("a", 0)
		newRollout("r1", 0)
		clk := clocktesting.NewFakeClock(time.Now())
		r := &RolloutReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), APIReader: k8sClient, Clock: clk}
		key := types.NamespacedName{Name: "r1", Namespace: ns}
		pass := func() fleetv1alpha1.Rollout {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
			var ro fleetv1alpha1.Rollout
			Expect(k8sClient.Get(ctx, key, &ro)).To(Succeed())
			return ro
		}
		pass() // assigns a
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "a", Namespace: ns}, a)).To(Succeed())
		a.Status.ObservedVersion = newV
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		Expect(pass().Status.SoakStart).NotTo(BeNil()) // the soak starts

		By("a soak saved without a record of the last pass starts again")
		var saved fleetv1alpha1.Rollout
		Expect(k8sClient.Get(ctx, key, &saved)).To(Succeed())
		saved.Status.LastPass = nil
		Expect(k8sClient.Status().Update(ctx, &saved)).To(Succeed())
		Expect(pass().Status.SoakStart).To(BeNil())
		Expect(pass().Status.SoakStart).NotTo(BeNil())

		clk.Step(time.Hour) // the controller was down for an hour; the cluster reports fresh again
		a.Status.LastSeen = &metav1.Time{Time: clk.Now()}
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		ro := pass()
		Expect(ro.Status.SoakedRings).To(BeEmpty()) // the unwatched hour does not count
		Expect(ro.Status.SoakStart).To(BeNil())
	})

	// onClusterUpdate returns a reconciler whose cluster writes go through fn.
	onClusterUpdate := func(fn func(write func() error) error) *RolloutReconciler {
		ww, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		c := interceptor.NewClient(ww, interceptor.Funcs{
			// Reads of a Rollout act like a stale cache: they never show a freeze.
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				err := c.Get(ctx, key, obj, opts...)
				if ro, ok := obj.(*fleetv1alpha1.Rollout); ok && ro.Spec.Frozen {
					ro.Spec.Frozen, ro.Generation = false, ro.Generation-1
				}
				return err
			},
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				if _, ok := obj.(*fleetv1alpha1.FleetCluster); !ok {
					return c.Update(ctx, obj, opts...)
				}
				return fn(func() error { return c.Update(ctx, obj, opts...) })
			},
		})
		return &RolloutReconciler{Client: c, Scheme: k8sClient.Scheme(), APIReader: k8sClient}
	}

	It("stops assigning when the gate is frozen between two cluster writes", func() {
		cluster("a", 0)
		cluster("b", 0)
		key := types.NamespacedName{Name: "r1", Namespace: ns}
		Expect(k8sClient.Create(ctx, &fleetv1alpha1.Rollout{
			ObjectMeta: metav1.ObjectMeta{Name: "r1", Namespace: ns},
			Spec:       fleetv1alpha1.RolloutSpec{TargetVersion: newV, MaxInFlight: 2},
		})).To(Succeed())

		r := onClusterUpdate(func(write func() error) error {
			err := write()
			var ro fleetv1alpha1.Rollout // someone freezes the gate right after the first write
			Expect(k8sClient.Get(ctx, key, &ro)).To(Succeed())
			ro.Spec.Frozen = true
			Expect(k8sClient.Update(ctx, &ro)).To(Succeed())
			return err
		})
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
		Expect(desired("a")).To(Equal(newV))
		Expect(desired("b")).To(Equal(oldV))
	})

	It("keeps the halt when withdrawing a cluster fails", func() {
		a := cluster("a", 0)
		b := cluster("b", 0)
		newRollout("r1", 0)
		for _, c := range []*fleetv1alpha1.FleetCluster{a, b} {
			c.Spec.DesiredVersion = newV
			Expect(k8sClient.Update(ctx, c)).To(Succeed())
		}
		a.Status.Phase = phaseFailed
		a.Status.UnhealthySince = &metav1.Time{Time: time.Now().Add(-time.Hour)}
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())

		key := types.NamespacedName{Name: "r1", Namespace: ns}
		r := onClusterUpdate(func(func() error) error { return errors.New("write refused") })
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
		Expect(err).To(HaveOccurred())

		var ro fleetv1alpha1.Rollout
		Expect(k8sClient.Get(ctx, key, &ro)).To(Succeed())
		Expect(ro.Status.Halted).To(BeTrue())
	})

	It("rolls started clusters back, records the soak and marks an overdue rollout", func() {
		a := cluster("a", 0)
		past := metav1.Time{Time: time.Now().Add(-time.Hour)}
		Expect(k8sClient.Create(ctx, &fleetv1alpha1.Rollout{
			ObjectMeta: metav1.ObjectMeta{Name: "r1", Namespace: ns},
			Spec:       fleetv1alpha1.RolloutSpec{TargetVersion: newV, PreviousVersion: oldV, Deadline: &past},
		})).To(Succeed())
		run("r1")
		Expect(desired("a")).To(Equal(newV))

		By("soaking once the ring is done: first pass starts the timer, second records the ring")
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "a", Namespace: ns}, a)).To(Succeed())
		a.Status.ObservedVersion = newV
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		b := cluster("b", 1) // outside the gate, so the rollout is not complete
		ro := run("r1")
		Expect(ro.Status.SoakStart).NotTo(BeNil())
		Expect(ro.Status.Overdue).To(BeTrue())
		ro = run("r1")
		Expect(ro.Status.SoakedRings).To(Equal([]int32{0}))

		By("a cluster going silent takes the soak back; it must soak again")
		a.Status.LastSeen = &past
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		ro = run("r1")
		Expect(ro.Status.SoakedRings).To(BeEmpty())
		a.Status.LastSeen = &metav1.Time{Time: time.Now()}
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		run("r1")
		ro = run("r1")
		Expect(ro.Status.SoakedRings).To(Equal([]int32{0}))

		By("the gate rises: the soak timer starts again for the new ring")
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "r1", Namespace: ns}, &ro)).To(Succeed())
		ro.Spec.AllowedRing = 1
		Expect(k8sClient.Update(ctx, &ro)).To(Succeed())
		ro = run("r1")
		Expect(ro.Status.SoakStart).To(BeNil())
		Expect(desired(b.Name)).To(Equal(newV))
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "b", Namespace: ns}, b)).To(Succeed())
		b.Spec.DesiredVersion = oldV // put b back so only a matters below
		Expect(k8sClient.Update(ctx, b)).To(Succeed())

		By("failing during the soak, with phase Done: the rollout halts and the cluster goes back")
		a.Status.Phase = "Done"
		a.Status.UnhealthySince = &past
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		ro = run("r1")
		Expect(ro.Status.Halted).To(BeTrue())
		Expect(desired("a")).To(Equal(oldV))
		Expect(desired(b.Name)).To(Equal(oldV))
	})
})
