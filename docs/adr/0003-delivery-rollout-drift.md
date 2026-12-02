# 0003: Delivery, rollout order, desired state, drift

Status: accepted, 2 Dec 2026

## Decision
1. **Delivery:** one highly available Argo CD per cell.
2. **Rollout order:** our own rollout controller. It assigns the new version to clusters one by one; a cluster only upgrades when the version has been assigned to it.
3. **Desired state:** Git is the source of truth for what to roll out and how: the target version, the rings and the gates. Each add-on release is an immutable versioned bundle. Which cluster has been given which version is controller state, shown in the fleet inventory and kept in an audit log.
4. **Per-cluster config:** labels and profiles. A cluster gets every profile its labels match (provider, site, ring, environment, capacity class). Exceptions are small override files with an expiry. CI renders the result per cluster in each pull request.
5. **Drift:** auto-corrected everywhere, production included.

## Delivery tool
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| One central Argo CD | 2 | 2 | 5 | 2 | 3 | 14 / 25 |
| **Argo CD per cell** | 4 | 4 | 3 | 3 | 4 | 18 / 25 |
| Argo CD in every cluster | 5 | 5 | 2 | 4 | 2 | 18 / 25 |
| Argo CD pull agent | 4 | 4 | 4 | 4 | 2 | 18 / 25 |
| AWS managed Argo CD | 3 | 4 | 3 | 1 | 3 | 14 / 25 |
| Flux in every cluster | 5 | 5 | 2 | 4 | 3 | 19 / 25 |

- Per cell adds no new credential concentration: the cell already holds cluster access for Cluster API.
- Flux is the runner-up: most autonomous, but no fleet view.
- AWS managed Argo CD supports EKS clusters only. The pull agent is pre-1.0; it is the later path to a single UI.

Operating model: changes go through Git. One fleet dashboard is built from all nine instances' metrics. Alerts carry cell, cluster, app and a link. The per-cell UIs are for drill-down.

Patterns: new clusters are registered in Argo CD automatically with their labels; ApplicationSets select clusters by label.

## Rollout, halt, rollback
The controller hands the version to clusters individually, in ring order:
- **In-flight limit:** a fixed number of clusters upgrade at once. The default is one. It is a setting of the rollout.
- **Exposure limit:** the first two rings are 3 and 12 clusters, 5% of the fleet together (assumption A2). No other cluster is assigned the version until both rings have soaked healthy. A fault that only shows after both soaks is contained by the failure budget and the in-flight limit, not by the 5% cap.
- **Soak:** a ring must stay healthy for its soak time before the next ring starts.
- **Fresh health:** stale health reports block progress.
- **Failure budget:** once failures reach the budget, the rollout halts.
- **Halt:** the controller assigns nothing more and withdraws every assignment that has not started. Those clusters stay on the old version. Upgrades already running finish; the in-flight limit keeps that number small. Backstop: a deny sync window on every Argo CD project.
- **Rollback:** assign the previous version to the clusters that got the new one (add-ons, policies, apps). Kubernetes versions do not roll back: roll forward or replace.
- **Cut-off clusters** are skipped. One that was assigned but had not started loses the assignment on halt, so it returns to the old version.

Rejected:
- One version pointer per ring: every cluster in the ring may start at once, so a rollout cannot be stopped inside a ring.
- A pointer per small batch: limits exposure only as finely as the batch size.
- Argo CD RollingSync (beta, gates on health only); Kargo (promotion-focused).

## Drift
- Prevent first: no write access to production clusters except through Git.
- Platform layer and workloads: Argo CD self-heal. Cluster shape: Cluster API. Node OS: replace the node. Foundation: scheduled OpenTofu plan, reviewed apply. Version lag: inventory, caught up by the rollout controller.
- Fields owned by a controller (for example autoscaled replicas) are ignored on purpose.
- Break-glass: auto-correct can be paused per cluster by an annotation that expires and raises an alert.
- Rejected: report-only in production (drift survives longest where it matters most; manual toil at 300 clusters).

## Consequences
- Nine Argo CD instances to keep identical.
- Known risk: unreachable clusters that fail slowly can delay healthy apps in the same instance. Mitigation: flaky clusters on their own controller shard; alerts on cluster connection status; effect limited to one cell.
- We own a controller. Its prototype is planned for this repo.
