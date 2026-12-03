# 0009: Prototype scope

Status: accepted, 3 Dec 2026

Implements the rollout rules of [0003](0003-delivery-rollout-drift.md). The scenario it demonstrates is described in [0007](0007-scenario.md).

## Context
The case asks for a working prototype of one part of the platform. It must log to STDOUT, expose metrics, and have a workflow to test, build and deploy (dry-run). No real infrastructure is provisioned.

## Decision
![The prototype: records, the controller, the simulator, and one round](img/0009-prototype.png)

The prototype is the **rollout controller**: a Kubernetes controller built with kubebuilder.

Two resource kinds:

| Kind | Holds |
|---|---|
| `FleetCluster` | One record per cluster. Spec: site, provider, ring, desired version. Status: observed version, unhealthy since, last seen, phase. |
| `Rollout` | Spec: target version, whether the change can be rolled back, the highest ring that may go (the gate), a freeze flag, soak time, failure budget, in-flight limit, deadline. Status: counts per phase, when the current soak started, which rings have soaked, halted and why, overdue. |

In production one copy runs in each cell and sees only that cell's clusters (ADR 0003, as revised in PR #17). The prototype runs one copy over all 300 records, as if the fleet were one cell. The rules are the same.

How it works:
- All decisions are in one function, `Plan(state, now)`. It makes no Kubernetes calls and takes the clock as input, so it is tested with a table of cases.
- The reconcile loop reads the `Rollout` and the `FleetCluster` records, calls `Plan`, and writes the result: a desired version on some clusters and the rollout status.
- Progress lives in `Rollout` status, so a restart loses nothing.
- Desired and observed version are separate. Unreachable is not the same as not upgraded.
- Setting the same desired version twice changes nothing.
- Within a ring, clusters go in name order, so the same state always gives the same result.
- A cluster counts as failed when it has started the upgrade and has reported unhealthy for longer than a set time (`failAfter`). A short unhealthy moment during an upgrade is not a failure.
- A failed cluster keeps its in-flight slot until it reports the target version.
- A cluster that is unhealthy before its turn is skipped like an unreachable one, so a cluster that was already sick cannot halt the rollout.
- Rolling back is a change too: it keeps to the in-flight limit. Clusters still changing go back at once; finished ones follow as places free up.
- Time in which the controller was not looking does not count toward a soak: after such a gap the soak starts again.
- A ring where every cluster is parked never counts as soaked: no evidence, no promotion. A person decides whether to raise the gate.
- A cluster that is still moving to any version counts toward the in-flight limit and is left alone until it finishes.

## Built and simulated
| Part | In the prototype | In production |
|---|---|---|
| Rollout rules | Built | The same code |
| Cluster records | 300 `FleetCluster` records in one API server | Each cell holds the records of its own clusters (ADR 0008, PR #13) |
| The gate in Git | The `Rollout` record is edited by the demo script | The rollout file in Git, pulled by every cell; a reviewed change moves the gate |
| The fleet freeze job | The demo sets the freeze flag | A small job that sets it when fleet alerts fire |
| Applying a version to a cluster | A simulator sets the observed version after a delay, or fails it | The cell upgrades the cluster (Cluster API) or delivers the add-on (Argo CD) |
| Health and reachability | The simulator flips them on a script | Reports from each cluster |
| Time | An injected clock, sped up in the demo | Real time |

## Acceptance cases
Each is a test and is asserted by the demo.

1. Only clusters whose ring is at or below the gate are assigned. A ring is reported as soaked only after its clusters stayed healthy for the soak time, with fresh health.
2. No more clusters upgrade at once than the in-flight limit.
3. When failures reach the budget the rollout halts and assignments that have not started are withdrawn.
4. A cluster that is unreachable before it is assigned is parked, the ring continues, and the cluster catches up when it returns. A cluster that goes silent after it was assigned blocks its ring until it reports again. Silence is never counted as a failure or as success; past a set time it shows as overdue.
5. After a halt, a returning cluster gets nothing new.
6. A controller restart in the middle of a rollout continues from the recorded status; the soak timer is kept.
7. Stale health blocks progress.
8. For add-ons, policies and apps, rollback assigns the previous version to the clusters that got the new one. A Kubernetes version rollout has no rollback: it halts and waits for a fixed version (ADR 0003).
9. A passed deadline shows in status and metrics.
10. Fail closed: with the freeze flag set, nothing new starts.
11. One rollout at a time: only the oldest unfinished rollout acts; later ones wait. A halted rollout stays halted and stops holding the queue, so a rollout with the fixed version can follow it. A cluster the halted rollout left in the middle of a change still counts toward the in-flight limit until it finishes or is rolled back. Kubernetes upgrades and add-on changes never run in parallel.

## Operations and signals
- **Logs:** structured JSON on STDOUT, with rollout, ring and cluster on every line.
- **Metrics:** `/metrics` with the framework's built-in controller metrics and: clusters per phase, current ring, halted, failures against budget, parked clusters, the deadline as a timestamp (time left is computed when read, so it is never stale).
- **Health:** `/healthz` and `/readyz`.
- **Workflow:** lint, unit and API tests, image build, manifests validated, server-side dry-run deploy to a throwaway cluster, and a smoke test that the image starts and serves metrics.
- **Demo:** `make demo` plays the three scenes: the CVE rollout, the bad add-on halted at the first canary, twelve unreachable clusters parked and caught up.

## Not built
The cells, Cluster API, Argo CD, the network, identity and secrets. They are designed in the other ADRs. The prototype does not talk to real clusters.

Rendering a cluster file into its `FleetCluster` record is not built either: the demo creates the records itself. [examples/fleet-config](../../examples/fleet-config) shows the files.

Three rollout rules from [0003](0003-delivery-rollout-drift.md) are also not built, and are the next work on the controller:
- **Gate freshness.** The controller reads the gate from its API server before each cluster, but it does not check when the gate was last refreshed from Git. A cell cut off from Git keeps working from its last copy.
- **Parked clusters and the queue.** A rollout is complete only when every cluster is done, so a cluster that stays parked keeps the rollout open and the next one waiting.
- **A limit per cell.** A Rollout has one in-flight limit. The 2 per data center cell and 3 per region cell of [0007](0007-scenario.md) need a per-site value.

## Why kubebuilder
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| **Controller with kubebuilder** | 4 | 4 | 4 | 4 | 4 | 20 / 25 |
| A standalone service with its own state and API | 3 | 3 | 3 | 3 | 2 | 14 / 25 |
| A script or pipeline job | 2 | 2 | 2 | 3 | 2 | 11 / 25 |

A controller gets durable state, retries, leader election, metrics and health endpoints from the framework, and its records can be read with the same tools as everything else. The cost is generated code; each generated part is explained in the repo's README.

## Consequences
- The simulator proves the rules, not real upgrade behaviour.
- The prototype runs against one API server; how the global layer is made highly available is outside it.
