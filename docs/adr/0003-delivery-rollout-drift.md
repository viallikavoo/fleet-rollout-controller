# 0003: Delivery, rollout order, desired state, drift

Status: accepted, 2 Dec 2026

## Decision
1. **Delivery:** one highly available Argo CD per cell.
2. **Rollout order:** our own rollout controller, one copy in each cell. It assigns the new version to its own clusters one by one; a cluster only upgrades when the version has been assigned to it. One gate in Git is the single decision point for the fleet.
3. **Desired state:** Git is the source of truth for what to roll out and how: the target version, the rings and the gates. Each add-on release is an immutable versioned bundle. Which cluster has been given which version is controller state in its cell, exported as metrics and kept in an audit log.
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

## Where the desired state lives
One Git repository for the fleet, separate from any controller's code. A worked example is in [examples/fleet-config](../../examples/fleet-config).

```
clusters/<site>/<cluster>.yaml   one short file per cluster: name, ring, environment, size
profiles/                        what a cluster gets for the labels it has
rollouts/                        one Rollout per change: the gate for the fleet
services/                        one file per service, written by the application team
```

- A person adds or changes a cluster file in a pull request. The site comes from the folder; the ring is a line in the file.
- The platform renders each cluster file into the Cluster API objects that build the cluster and into the cluster's record (`FleetCluster`) for the rollout controller. CI shows the rendered result in the pull request.
- Each cell's Argo CD pulls its own `clusters/<site>/` folder, plus `profiles/` and `rollouts/`.
- An application team adds or changes its service file ([0006](0006-team-interface.md)). It states needs; the platform matches them to cluster labels and deploys through Argo CD. Teams get no write access to a cluster.
- Who owns a cluster's version: the cluster file gives the version the cluster is built with. After that the rollout controller owns it. Argo CD is told to ignore that one field on the Cluster API object, so correcting drift never undoes an upgrade.
- A person writes the Rollout file. The rollout controller writes only the desired version on cluster records.

## Rollout, halt, rollback
Three pieces:

1. **A rollout controller in each cell.** It works on its own cell's clusters only. It reads their health from Cluster API and Argo CD in the same cell, and applies a version by setting it on the cluster's Cluster API definition or as the cluster's add-on version for Argo CD.
2. **One gate in Git.** The rollout file holds the target version, the rules, the highest ring that may go, and a freeze flag. Every cell pulls it through Argo CD. Moving to the next ring is a change to that file.
3. **One fleet freeze job.** A small stateless job watches fleet-wide alerts. If they fire, it sets the freeze flag in Git, and it blocks a ring promotion while they fire. It can write to the gate file only.

Rules every controller enforces:
- **Ring gate:** it only assigns clusters whose ring is at or below the gate.
- **Fail closed:** it re-reads the gate before each cluster. If the gate is frozen, or has not been refreshed from Git recently, it starts nothing new.
- **In-flight limit:** a fixed number of its clusters upgrade at once. The default is one. It is a setting of the rollout.
- **Soak and fresh health:** a ring in the cell counts as done only when its clusters have stayed healthy for the soak time. Stale health does not count.
- **Failure budget:** when failures in the cell reach the budget, the cell halts.
- **Halt:** it assigns nothing more and withdraws every assignment that has not started. Those clusters stay on the old version. Upgrades already running finish.
- **Rollback:** assign the previous version to the clusters that got the new one (add-ons, policies, apps). Kubernetes versions do not roll back: roll forward or replace.
- **Cut-off clusters** are skipped. One that was assigned but had not started loses the assignment on halt.

The 5% limit (assumption A2) is a fleet-wide rule, so it is met by ring sizes, not by any one controller: rings 0 and 1 are 3 and 12 clusters, 15 in total, spread over the cells. Even if every cell starts at once, a release cannot reach more than 15 clusters before the gate moves. A fault that shows later is contained by each cell's failure budget and by the fleet freeze.

Promotion to the next ring is a reviewed change to the gate. A required check allows it only when:
- every cell that has clusters in the current ring reports, with fresh metrics, that its part of the ring has soaked healthy, and
- no fleet alert is firing.

A cell that is silent does not count as done. It blocks the promotion until it reports again or an operator records an exception for it. Promotion can be automated later by having a job open that change.

### Where the controller runs
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| One controller above all cells | 3 | 3 | 5 | 3 | 3 | 17 / 25 |
| **One controller per cell, one gate in Git, one freeze job** | 4 | 5 | 2 | 4 | 3 | 18 / 25 |

- A controller above the cells needs a way to send assignments down and get status back, a highly available home of its own, and reach or credentials into every cell.
- A controller in the cell sits next to what it reads and writes. Cells only pull. A cut-off cell cannot refresh the gate, so it stops safely.
- Published practice points the same way: keep one definition and one stop signal, run the work regionally, avoid a global control system in the path (AWS, Datadog), and gate between waves on health signals.
- The weak spot is visibility: nine statuses. They are combined on the central dashboard.

Rejected:
- One version pointer per ring: every cluster in the ring may start at once, so a rollout cannot be stopped inside a ring.
- A pointer per small batch: limits exposure only as finely as the batch size.
- Argo CD RollingSync (beta, gates on health only); Kargo (promotion-focused).

## Drift
- Prevent first: no write access to production clusters except through Git.
- Platform layer and workloads: Argo CD self-heal. Cluster shape: Cluster API. Node OS: replace the node. Foundation: scheduled OpenTofu plan, reviewed apply. Version lag: fleet metrics, caught up by the rollout controller.
- Fields owned by a controller (for example autoscaled replicas) are ignored on purpose.
- Break-glass: auto-correct can be paused per cluster by an annotation that expires and raises an alert.
- Rejected: report-only in production (drift survives longest where it matters most; manual toil at 300 clusters).

## Consequences
- Nine Argo CD instances to keep identical.
- Known risk: unreachable clusters that fail slowly can delay healthy apps in the same instance. Mitigation: flaky clusters on their own controller shard; alerts on cluster connection status; effect limited to one cell.
- We own a controller, a gate format and a small freeze job. Nine copies of the controller must stay on the same version; they are rolled out cell by cell.
- Git is in the path of every rollout: a halt takes effect within the pull interval, and a cell that loses Git starts nothing new.
- The prototype of the controller is in this repository ([0009](0009-prototype-scope.md)).
