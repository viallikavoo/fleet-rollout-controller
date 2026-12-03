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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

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
		r := &RolloutReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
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
	})

	It("halts on a failure and withdraws what has not started", func() {
		a := cluster("a", 0)
		b := cluster("b", 0)
		newRollout("r1", 0)
		for _, c := range []*fleetv1alpha1.FleetCluster{a, b} {
			c.Spec.DesiredVersion = newV
			Expect(k8sClient.Update(ctx, c)).To(Succeed())
		}
		a.Status.Phase = "Upgrading" // started, and unhealthy for longer than failAfter
		a.Status.UnhealthySince = &metav1.Time{Time: time.Now().Add(-time.Hour)}
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())

		ro := run("r1")
		Expect(ro.Status.Halted).To(BeTrue())
		Expect(ro.Status.HaltReason).To(Equal("1 failed, budget 1"))
		Expect(desired("b")).To(Equal(oldV))
	})

	It("lets only the oldest unfinished rollout act, then marks it complete", func() {
		a := cluster("a", 0)
		newRollout("r1", 0)
		time.Sleep(1100 * time.Millisecond) // creation time has one-second precision
		newRollout("r2", 0)

		run("r2")
		Expect(desired("a")).To(Equal(oldV))
		run("r1")
		Expect(desired("a")).To(Equal(newV))

		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "a", Namespace: ns}, a)).To(Succeed())
		a.Status.ObservedVersion = newV
		Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
		ro := run("r1")
		Expect(ro.Status.Done).To(Equal(int32(1)))
		Expect(ro.Status.Conditions).To(HaveLen(1))
	})
})
