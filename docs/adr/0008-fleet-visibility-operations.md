# 0008: Fleet visibility and day-2 operations

Status: proposed, 3 Dec 2026

Builds on [0002](0002-management-plane.md) (nine cells, a thin global layer) and [0003](0003-delivery-rollout-drift.md) (Argo CD and a rollout controller in each cell, drift). Assumes the controller-per-cell revision of 0003 (PR #17).

## Context
Nine cells mean nine Cluster API, nine Argo CD and nine rollout controller instances. Nobody should have to look in nine places to know the state of the fleet, and the common operations must be explicit and safe.

## Decision
**Cluster records stay in each cell.**
- One record per cluster in its own cell: site, provider, ring, Kubernetes version, node image, add-on versions, health, last seen.
- The cell's rollout controller keeps them current from Cluster API and Argo CD next to it. A record that is not refreshed in time is stale; a stale cluster is treated as unreachable, not as healthy.
- Nothing is reported to a central database. The fleet view is built from metrics.

**One dashboard is the operator's single view.**
- Every rollout controller exports its progress as metrics: current ring, clusters done, failed and parked, whether it has halted, and each cluster's version.
- The central dashboard adds the nine cells up. It answers "how far is this rollout", "which clusters run version X" and "which clusters are behind".
- The operator reads that dashboard. They do not watch nine Argo CD instances or nine rollout statuses.
- When a person is needed, an alert comes to them with the rollout, the cluster and the cell. Only then do they open that one cell, through the link.

**One place for metrics and alerts.**
- Every cell forwards its metrics to a central store, tagged with the cell name: Cluster API, Argo CD, the rollout controller, and each cluster's health.
- Fleet dashboards: version compliance, rollout progress, parked and overdue clusters, drift per cluster, cell health.
- Alerts carry cell, cluster and a link to the right place. The main ones: rollout halted, deadline at risk, cluster stale, cell down, drift not corrected, backup of a cell failed.

**An audit trail.**
- Git history for every declared change.
- The rollout controller's log of which cluster was assigned which version, when, and why a rollout halted.
- Kubernetes audit logs from the cells, sent to central storage that the cells cannot delete from.

**Explicit operations.** Each is a reviewed change or a recorded action, never an ad-hoc edit.

| Operation | How |
|---|---|
| Start a rollout | A rollout file merged in Git. Every cell pulls it. |
| Move to the next ring | A reviewed change to the gate in the rollout file. A required check blocks it during soak or while fleet alerts fire. |
| Halt or resume | The freeze flag in the rollout file. A cell also halts by itself on its failure budget, and the fleet freeze job sets the flag when fleet alerts fire. |
| Park or unpark a cluster | A label. A cluster that is unreachable before it is assigned a version is parked automatically. One that goes silent after it was assigned is not parked: it blocks its ring until it reports again or an operator records an exception ([0007](0007-scenario.md)). |
| Exception (skip a cluster, miss a deadline) | A record with an owner and an expiry |
| Break-glass | Pause auto-correct on one cluster with an annotation that expires and alerts ([0003](0003-delivery-rollout-drift.md)) |
| Decommission a cluster | Two-step reviewed change ([0002](0002-management-plane.md)) |
| Upgrade the management plane | Cell by cell, the same ring idea as for workloads |

**The management plane has its own targets.** Examples: freshness of cluster records, time from merge to a cluster starting its change, how long a cell may be unable to make changes.

## Where the fleet view comes from
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| **Records per cell, fleet view from central metrics** | 5 | 5 | 4 | 4 | 4 | 22 / 25 |
| A central inventory that every cell reports to | 3 | 3 | 5 | 3 | 3 | 17 / 25 |
| Ask every cell on demand | 3 | 3 | 3 | 4 | 3 | 16 / 25 |

A central inventory is one more system that every cell must reach and that rollouts would depend on. Metrics already flow to one place, so the fleet view costs nothing extra. Asking nine cells on demand is slow and fails when one cell is down.

## Consequences
- The fleet view is as fresh as the metrics. It is for people and alerts; no controller depends on it.
- A cut-off cell stops sending metrics and shows as stale, which is the correct signal.
- "Which clusters run version X" is a metrics query, not a database query.
- Central metrics for 300 clusters need their own capacity planning.

## Open checks
- Where the fleet freeze job runs.
- Retention for audit logs.
