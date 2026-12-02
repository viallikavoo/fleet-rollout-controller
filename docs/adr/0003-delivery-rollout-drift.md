# 0003: Delivery, rollout order, desired state, drift

Status: accepted, 2 Dec 2026

## Decision
1. **Delivery:** one highly available Argo CD per cell.
2. **Rollout order:** our own rollout controller. It moves a version pointer per ring; clusters in the ring follow it.
3. **Desired state:** Git is the source of truth. Each add-on release is an immutable versioned bundle.
4. **Per-cluster config:** labels and profiles. A cluster gets every profile its labels match (provider, site, ring, environment, capacity class). Exceptions are small override files with an expiry. CI renders the result per cluster in each pull request.
5. **Drift:** auto-corrected everywhere, production included.

## Delivery tool
| Option | R | S | V | Sec | D2 | Total |
|---|---|---|---|---|---|---|
| One central Argo CD | 2 | 2 | 5 | 2 | 3 | 14 |
| **Argo CD per cell** | 4 | 4 | 3 | 3 | 4 | 18 |
| Argo CD in every cluster | 5 | 5 | 2 | 4 | 2 | 18 |
| Argo CD pull agent | 4 | 4 | 4 | 4 | 2 | 18 |
| AWS managed Argo CD | 3 | 4 | 3 | 1 | 3 | 14 |
| Flux in every cluster | 5 | 5 | 2 | 4 | 3 | 19 |

- Per cell adds no new credential concentration: the cell already holds cluster access for Cluster API.
- Flux is the runner-up: most autonomous, but no fleet view.
- AWS managed Argo CD supports EKS clusters only. The pull agent is pre-1.0; it is the later path to a single UI.

Operating model: changes go through Git. One fleet dashboard is built from all nine instances' metrics. Alerts carry cell, cluster, app and a link. The per-cell UIs are for drill-down.

Patterns: new clusters are registered in Argo CD automatically with their labels; ApplicationSets select clusters by label.

## Rollout, halt, rollback
- Halt: the controller stops moving pointers. Backstop: a deny sync window on every project.
- Rollback: move the pointer back (add-ons, policies, apps). Kubernetes versions do not roll back: roll forward or replace.
- A cut-off cluster gets nothing new while away and catches up on return.
- Rejected: Argo CD RollingSync (beta, gates on health only); Kargo (promotion-focused).

## Drift
- Prevent first: no write access to production clusters except through Git.
- Platform layer and workloads: Argo CD self-heal. Cluster shape: Cluster API. Node OS: replace the node. Foundation: scheduled OpenTofu plan, reviewed apply. Version lag: inventory, caught up by the rollout controller.
- Fields owned by a controller (for example autoscaled replicas) are ignored on purpose.
- Break-glass: auto-correct can be paused per cluster by an annotation that expires and raises an alert.
- Rejected: report-only in production (drift survives longest where it matters most; manual toil at 300 clusters).

## Consequences
- Nine Argo CD instances to keep identical.
- Known risk: unreachable clusters that fail slowly can delay healthy apps in the same instance. Mitigation: flaky clusters on their own controller shard; alerts on cluster connection status; effect limited to one cell.
- We own a controller (the prototype in this repo).
