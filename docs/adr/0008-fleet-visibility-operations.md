# 0008: Fleet visibility and day-2 operations

Status: proposed, 3 Dec 2026

Builds on [0002](0002-management-plane.md) (nine cells, a thin global layer) and [0003](0003-delivery-rollout-drift.md) (Argo CD per cell, the rollout controller, drift).

## Context
Nine cells mean nine Cluster API and nine Argo CD instances. Nobody should have to look in nine places to know the state of the fleet, and the common operations must be explicit and safe.

## Decision
**One fleet inventory, in the global layer.**
- One record per cluster: site, provider, ring, Kubernetes version, node image, add-on versions, health, last seen.
- Each cell reports its clusters. A record that is not refreshed in time is marked stale; a stale cluster is treated as unreachable, not as healthy.
- The inventory answers "which clusters run version X" and "which clusters are behind" in one query. The rollout controller reads it.

**The rollout status is the operator's single view of a rollout.**
- The rollout controller follows the rollout across all nine cells and writes progress onto the rollout itself: current ring, clusters done, failed and parked, and whether it has halted.
- The operator reads that one status, or the dashboard built from it. They do not watch nine Argo CD instances.
- When a person is needed, an alert comes to them with the rollout, the cluster and the cell. Only then do they open that one cell's Argo CD, through the link.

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
| Start a rollout | A rollout definition merged in Git |
| Halt or resume | One field on the rollout; halting also happens by itself on the failure budget |
| Park or unpark a cluster | A label. A cluster that is unreachable before it is assigned a version is parked automatically. One that goes silent after it was assigned is not parked: it blocks its ring until it reports again or an operator records an exception ([0007](0007-scenario.md)). |
| Exception (skip a cluster, miss a deadline) | A record with an owner and an expiry |
| Break-glass | Pause auto-correct on one cluster with an annotation that expires and alerts ([0003](0003-delivery-rollout-drift.md)) |
| Decommission a cluster | Two-step reviewed change ([0002](0002-management-plane.md)) |
| Upgrade the management plane | Cell by cell, the same ring idea as for workloads |

**The management plane has its own targets.** Examples: inventory freshness, time from merge to a cluster starting its change, how long a cell may be unable to make changes.

## Where the inventory lives
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| **Cluster records in the global layer, fed by the cells** | 4 | 4 | 5 | 4 | 4 | 21 / 25 |
| Ask every cell on demand | 3 | 3 | 3 | 4 | 3 | 16 / 25 |
| A separate inventory service with its own database | 4 | 4 | 5 | 3 | 2 | 18 / 25 |

Asking nine cells on demand is slow and fails when one cell is down. A separate service is one more system to run; the records can live as resources next to the rollout controller, which needs them anyway.

## Consequences
- The global layer is a dependency for rollouts and for the fleet view. If it is down, no new rollout starts; cells and clusters keep working.
- Cells must be able to reach the global layer to report. A cut-off cell shows as stale, which is the correct signal.
- Central metrics for 300 clusters need their own capacity planning.

## Open checks
- Where the global layer runs and how it is made highly available.
- Retention for audit logs.
