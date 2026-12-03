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

// Demo runs the real controller against a local API server and plays three
// scenes. A simulator stands in for the cells: it "upgrades" a cluster six
// simulated hours after the controller assigns it a version. Time is a clock
// the demo moves forward, so days pass in seconds. Each scene checks its
// outcome; the program exits non-zero if a check fails.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	clocktesting "k8s.io/utils/clock/testing"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	fleetv1alpha1 "github.com/viallikavoo/fleet-rollout-controller/api/v1alpha1"
	"github.com/viallikavoo/fleet-rollout-controller/internal/controller"
)

const (
	oldV, newV = "1.4.2", "1.5.0"
	rollout    = "change"

	tick = 100 * time.Millisecond // real time between simulator steps
	step = time.Hour              // simulated time added per step

	// Simulated durations.
	upgradeTime = 6 * time.Hour  // one cluster upgrade (assumption A4)
	soak        = 24 * time.Hour // a ring stays healthy this long before the gate rises
	failAfter   = time.Hour      // unhealthy this long after starting means failed
	staleAfter  = 12 * time.Hour // no report this long means unreachable
	deadline    = 14 * 24 * time.Hour
)

// ringSizes is the whole fleet: 300 clusters in rings of 3, 12, 75 and 210.
var ringSizes = []int{3, 12, 75, 210}

const fleet = 300

// clk is the one clock shared by the controller and the simulator.
var clk = clocktesting.NewFakeClock(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))

// scene is one story: its rollout, and which clusters misbehave.
type scene struct {
	name, ns    string
	previous    string // set for changes that can be rolled back
	maxInFlight int32
	bad         map[string]bool // unhealthy once they run the new version
	down        map[string]bool // unreachable: they report nothing
	sawNew      map[string]bool // every cluster that ever ran the new version
	began       time.Time       // simulated start, for the day count
	mu          sync.Mutex      // guards down and sawNew; the simulator runs beside the scene
}

func (s *scene) isDown(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.down[name]
}

func (s *scene) ranNew() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sawNew)
}

func main() {
	if err := run(); err != nil {
		fmt.Println("DEMO FAILED:", err)
		os.Exit(1)
	}
	fmt.Println("\nAll three scenes passed.")
}

func run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The controller's own JSON logs go to a file, so the story stays readable.
	logFile, err := os.Create(filepath.Join("bin", "demo-controller.log"))
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()
	ctrl.SetLogger(zap.New(zap.WriteTo(logFile)))

	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = fleetv1alpha1.AddToScheme(scheme)

	crds := []string{filepath.Join("config", "crd", "bases")}
	env := &envtest.Environment{CRDDirectoryPaths: crds, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		return fmt.Errorf("start the local API server (run through `make demo`): %w", err)
	}
	defer func() { _ = env.Stop() }()

	mgr, err := ctrl.NewManager(cfg, ctrl.Options{Scheme: scheme, Metrics: metricsserver.Options{BindAddress: "0"}})
	if err != nil {
		return err
	}
	r := &controller.RolloutReconciler{Client: mgr.GetClient(), Scheme: scheme, APIReader: mgr.GetAPIReader(),
		StaleAfter: staleAfter, Recheck: tick, Clock: clk}
	if err := r.SetupWithManager(mgr); err != nil {
		return err
	}
	go func() { _ = mgr.Start(ctx) }()

	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	for _, play := range []func(context.Context, client.Client) error{sceneUpgrade, sceneBadAddon, sceneUnreachable} {
		if err := play(ctx, c); err != nil {
			return err
		}
	}
	fmt.Println("\nController logs:", logFile.Name())
	return nil
}

// Scene 1: a Kubernetes upgrade goes ring by ring until every cluster is done.
func sceneUpgrade(ctx context.Context, c client.Client) error {
	s := &scene{name: "1. Critical upgrade, ring by ring, 21 at a time", maxInFlight: 21}
	stop, err := s.start(ctx, c)
	if err != nil {
		return err
	}
	defer stop()
	if err := s.until(ctx, c, "every cluster is on the new version and the rollout is complete",
		func(ro *fleetv1alpha1.Rollout) bool { return complete(ro) && s.ranNew() == fleet }); err != nil {
		return err
	}
	if day := s.day(); day > 14 {
		return fmt.Errorf("finished on day %d, after the 14-day deadline", day)
	}
	fmt.Printf("   finished on day %d of 14\n", s.day())
	return nil
}

// Scene 2: an add-on breaks the first cluster. The rollout halts and goes back.
func sceneBadAddon(ctx context.Context, c client.Client) error {
	s := &scene{name: "2. Bad add-on, stopped at the first cluster", previous: oldV, maxInFlight: 1,
		bad: map[string]bool{"c-000": true}}
	stop, err := s.start(ctx, c)
	if err != nil {
		return err
	}
	defer stop()
	halted := func(ro *fleetv1alpha1.Rollout) bool { return ro.Status.Halted }
	if err := s.until(ctx, c, "the rollout halts", halted); err != nil {
		return err
	}
	if err := s.until(ctx, c, "every cluster is back on the previous version", func(*fleetv1alpha1.Rollout) bool {
		onOld := func(fc *fleetv1alpha1.FleetCluster) bool { return fc.Status.ObservedVersion == oldV }
		return s.count(ctx, c, onOld) == fleet
	}); err != nil {
		return err
	}
	if n := s.ranNew(); n != 1 {
		return fmt.Errorf("%d clusters got the bad add-on, want 1", n)
	}
	fmt.Printf("   exposure: 1 of %d clusters\n", fleet)
	return nil
}

// Scene 3: twelve clusters are unreachable. They are parked, the rest finish,
// and the twelve catch up when they return.
func sceneUnreachable(ctx context.Context, c client.Client) error {
	s := &scene{name: "3. Twelve on-prem clusters unreachable", maxInFlight: 21, down: map[string]bool{}}
	for i := range 12 {
		s.down[fmt.Sprintf("c-%03d", 100+i)] = true
	}
	stop, err := s.start(ctx, c)
	if err != nil {
		return err
	}
	defer stop()
	if err := s.until(ctx, c, "288 done, 12 parked, none failed", func(ro *fleetv1alpha1.Rollout) bool {
		return ro.Status.Done == fleet-12 && ro.Status.Parked == 12 && ro.Status.Failed == 0 && !ro.Status.Halted
	}); err != nil {
		return err
	}
	fmt.Println("   the twelve clusters return")
	s.mu.Lock()
	clear(s.down)
	s.mu.Unlock()
	return s.until(ctx, c, "they catch up and the rollout is complete", complete)
}

// day is the simulated day of the scene, starting at 1.
func (s *scene) day() int { return int(clk.Since(s.began)/(24*time.Hour)) + 1 }

func complete(ro *fleetv1alpha1.Rollout) bool {
	return meta.IsStatusConditionTrue(ro.Status.Conditions, "Complete")
}

// start creates the scene's clusters and rollout and runs the simulator.
func (s *scene) start(ctx context.Context, c client.Client) (stop func(), err error) {
	fmt.Printf("\n== %s\n", s.name)
	s.sawNew, s.began = map[string]bool{}, clk.Now()
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "demo-"}}
	if err := c.Create(ctx, ns); err != nil {
		return nil, err
	}
	s.ns = ns.Name

	i := 0
	for ring, size := range ringSizes {
		for range size {
			fc := &fleetv1alpha1.FleetCluster{
				ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("c-%03d", i), Namespace: s.ns},
				Spec: fleetv1alpha1.FleetClusterSpec{
					Site: "dc1", Provider: "onprem", Ring: int32(ring), DesiredVersion: oldV,
				},
			}
			if err := c.Create(ctx, fc); err != nil {
				return nil, err
			}
			fc.Status.ObservedVersion = oldV
			if !s.down[fc.Name] {
				fc.Status.LastSeen = &metav1.Time{Time: clk.Now()}
			}
			if err := c.Status().Update(ctx, fc); err != nil {
				return nil, err
			}
			i++
		}
	}
	ro := &fleetv1alpha1.Rollout{
		ObjectMeta: metav1.ObjectMeta{Name: rollout, Namespace: s.ns},
		Spec: fleetv1alpha1.RolloutSpec{TargetVersion: newV, PreviousVersion: s.previous, MaxInFlight: s.maxInFlight,
			Soak: metav1.Duration{Duration: soak}, FailAfter: metav1.Duration{Duration: failAfter},
			Deadline: &metav1.Time{Time: clk.Now().Add(deadline)}},
	}
	if err := c.Create(ctx, ro); err != nil {
		return nil, err
	}

	simCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.simulate(simCtx, c)
	}()
	return func() { cancel(); <-done }, nil
}

// simulate plays the cells and the person who promotes the rollout.
func (s *scene) simulate(ctx context.Context, c client.Client) {
	started := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(tick):
		}
		clk.Step(step)
		now := clk.Now()
		var list fleetv1alpha1.FleetClusterList
		if c.List(ctx, &list, client.InNamespace(s.ns)) != nil {
			continue
		}
		for i := range list.Items {
			fc := &list.Items[i]
			if s.isDown(fc.Name) {
				continue // unreachable: no report at all
			}
			st := &fc.Status
			before := *st
			switch begun, ok := started[fc.Name]; {
			case fc.Spec.DesiredVersion == st.ObservedVersion:
				delete(started, fc.Name)
			case !ok:
				started[fc.Name] = now
				st.Phase = "Upgrading"
			case now.Sub(begun) >= upgradeTime:
				st.ObservedVersion, st.Phase = fc.Spec.DesiredVersion, "Done"
				delete(started, fc.Name)
			}
			if st.ObservedVersion == newV {
				s.mu.Lock()
				s.sawNew[fc.Name] = true
				s.mu.Unlock()
			}
			switch sick := s.bad[fc.Name] && st.ObservedVersion == newV; {
			case sick && st.UnhealthySince == nil:
				st.UnhealthySince = &metav1.Time{Time: now}
				fmt.Printf("   %s reports unhealthy on %s\n", fc.Name, newV)
			case !sick:
				st.UnhealthySince = nil
			}
			// Report on a change, and otherwise often enough to stay reachable.
			if *st != before || before.LastSeen == nil || now.Sub(before.LastSeen.Time) > staleAfter/2 {
				st.LastSeen = &metav1.Time{Time: now}
				_ = c.Status().Update(ctx, fc) // a conflict is retried on the next tick
			}
		}

		// Promotion: in the design this is a reviewed change in Git, made once
		// the ring has soaked. Here the demo makes it.
		var ro fleetv1alpha1.Rollout
		if c.Get(ctx, client.ObjectKey{Namespace: s.ns, Name: rollout}, &ro) != nil {
			continue
		}
		if ring := ro.Spec.AllowedRing; slices.Contains(ro.Status.SoakedRings, ring) && int(ring) < len(ringSizes)-1 {
			ro.Spec.AllowedRing++
			if c.Update(ctx, &ro) == nil {
				fmt.Printf("   ring %d soaked healthy; gate raised to ring %d\n", ring, ring+1)
			}
		}
	}
}

// until waits for the rollout to reach a state, printing progress as it changes.
func (s *scene) until(ctx context.Context, c client.Client, what string, ok func(*fleetv1alpha1.Rollout) bool) error {
	last := ""
	giveUp := time.Now().Add(3 * time.Minute) // real time
	for time.Now().Before(giveUp) {
		var ro fleetv1alpha1.Rollout
		if err := c.Get(ctx, client.ObjectKey{Namespace: s.ns, Name: rollout}, &ro); err != nil {
			return err
		}
		st := ro.Status
		line := fmt.Sprintf("gate=ring %d  done=%d upgrading=%d pending=%d parked=%d failed=%d halted=%t",
			ro.Spec.AllowedRing, st.Done, st.Upgrading, st.Pending, st.Parked, st.Failed, st.Halted)
		if line != last {
			fmt.Printf("   day %2d  %s\n", s.day(), line)
			last = line
		}
		if st.Upgrading > s.maxInFlight {
			return fmt.Errorf("%d clusters upgrading, limit %d", st.Upgrading, s.maxInFlight)
		}
		if ok(&ro) {
			fmt.Println("   OK:", what)
			return nil
		}
		time.Sleep(tick)
	}
	return fmt.Errorf("timed out waiting until %s", what)
}

func (s *scene) count(ctx context.Context, c client.Client, match func(*fleetv1alpha1.FleetCluster) bool) int {
	var list fleetv1alpha1.FleetClusterList
	if c.List(ctx, &list, client.InNamespace(s.ns)) != nil {
		return -1
	}
	n := 0
	for i := range list.Items {
		if match(&list.Items[i]) {
			n++
		}
	}
	return n
}
