# fleet-rollout-controller

A prototype rollout controller for a fleet of 300 Kubernetes clusters, on-prem and in AWS. Its job, once built: roll a change across the fleet ring by ring, one cluster at a time, halt when failures reach a budget, and park clusters it cannot reach.

The design is summarised in [docs/design.md](docs/design.md) ([PDF, 3 pages](docs/design.pdf)); each decision has an ADR in [docs/adr](docs/adr). This controller implements the rollout rules of [ADR 0003](docs/adr/0003-delivery-rollout-drift.md). Its scope is set in [ADR 0009](docs/adr/0009-prototype-scope.md).

**Status: in progress.** The controller assigns versions inside the gate, keeps to the in-flight limit, halts on the failure budget, withdraws assignments that have not started, parks clusters it cannot reach, and runs one rollout at a time. It records when a ring has soaked, rolls a halted change back to the previous version when there is one, flags an overdue rollout, and exports rollout metrics.

## The two resource kinds
![FleetCluster and Rollout: their fields and how they work together](docs/img/resource-kinds.png)

## What is here

| Path | What it is |
|---|---|
| `api/v1alpha1/*_types.go` | The two resource kinds: `FleetCluster` (one record per cluster) and `Rollout` (one change and its rules). Hand-written. |
| `internal/controller/` | The reconcile loop. Hand-written. |
| `cmd/main.go` | Starts the manager, which runs the controller and serves metrics and health checks. Generated, with JSON logging on stdout set by hand. |
| `api/v1alpha1/zz_generated.deepcopy.go` | Copy functions every Kubernetes type needs. Generated. |
| `config/crd/` | Teaches Kubernetes the two kinds. Generated from the Go types. |
| `config/rbac/` | The controller's permissions. Generated from comments above the reconcile function. |
| `config/manager/`, `config/default/` | The Deployment and the Kustomize glue. Generated. |
| `test/e2e/` | Runs the image in a throwaway cluster and checks it starts, logs JSON and serves metrics. Generated, plus one check. |
| `Makefile`, `Dockerfile` | Build, test and image targets. Generated, plus a few repo targets at the end. |
| `scripts/`, `.claude/` | The agent review flow, see [CONTRIBUTING.md](CONTRIBUTING.md). |

Generated means produced by [kubebuilder](https://book.kubebuilder.io/), the standard tool for writing Kubernetes controllers. The library underneath (controller-runtime) watches resources, calls the reconcile loop when something changes, retries with backoff, exposes metrics and handles leader election.

## Example fleet configuration
[examples/fleet-config](examples/fleet-config) shows the Git repository that drives the fleet: a cluster file, the objects generated from it, a profile, two Rollout files and a service file. A test checks the Rollout and cluster-record files against the types.

## Run the checks

```sh
make ci               # lint, unit and API tests, shell lint
make deploy-dry-run   # server-side dry-run of the install against your current cluster
make test-e2e         # needs Docker and kind: builds the image and runs it in a throwaway cluster
```

## Run the demo

```sh
make demo             # under two minutes; needs no cluster and no Docker
```

It runs the real controller against a local API server. A simulator plays the cells: it "upgrades" a cluster six simulated hours after the controller assigns it a version. Time is a clock the demo moves forward, so the 14 days pass in seconds and each line shows the day. The fleet is full size: 300 clusters in rings of 3, 12, 75 and 210. Three scenes, each checked:

1. **Critical upgrade:** ring by ring, 21 at a time, each ring soaks before the gate is raised, until all 300 are done, on day 9 of 14.
2. **Bad add-on:** the first cluster turns unhealthy, the rollout halts and puts it back on the previous version. Exposure: 1 of 300.
3. **Twelve clusters unreachable:** they are parked, not failed; the other 288 finish; the twelve catch up when they return.

The demo raises the gate itself once a ring has soaked. In the design that step is a reviewed change in Git.

Go is pinned to 1.26 in the Makefile, the release the scaffold and the linter support.

## Signals

- **Logs:** JSON on stdout.
- **Metrics:** `/metrics`, served over HTTPS with authentication, including the built-in controller metrics.
  Per rollout (labels `namespace`, `rollout`): `fleet_rollout_clusters{phase}` (pending, upgrading, done, failed, parked), `fleet_rollout_allowed_ring`, `fleet_rollout_halted`, `fleet_rollout_failure_budget`, `fleet_rollout_deadline_timestamp_seconds` (time left is this minus `time()`).
- **Health:** `/healthz` and `/readyz`.

## How this was built

AI agents write and review the code. A human makes every design decision and merges every change. See [AGENTS.md](AGENTS.md) and [CONTRIBUTING.md](CONTRIBUTING.md).
