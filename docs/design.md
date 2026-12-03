# Fleet platform: design

A platform for 300 Kubernetes clusters: 120 on bare metal in 6 data centers, 180 on EKS in 3 AWS regions. Application teams state what a service needs; the platform decides where it runs. Each decision below has an ADR in [docs/adr](adr) with the options that were scored and rejected. Assumptions are in [assumptions.md](assumptions.md).

![Fleet architecture](img/architecture.png)

**How it fits together.** The fleet is split into nine **cells**, one per data center and one per region. A cell is a small management cluster that creates, upgrades and delivers to its own clusters and nothing else. There is no global cluster. What the cells share is Git, which holds all desired state and one **gate** for rollouts, and a central place for metrics. A cell outage stops changes at one site; workloads keep running.

## The five areas

| Area | Decision | Why |
|---|---|---|
| **Cluster lifecycle** ([0001](adr/0001-cluster-lifecycle.md), [0002](adr/0002-management-plane.md)) | OpenTofu owns what outlives a cluster (accounts, networks, the cells). Cluster API owns every cluster: the EKS provider in AWS, Metal3 with Ubuntu and kubeadm on bare metal. Nodes are never patched in place: a change is a new image and nodes are replaced. | One interface on both sides. Cluster API reconciles continuously and works on all clusters in parallel; Terraform alone acts only when run. |
| **Workload delivery** ([0003](adr/0003-delivery-rollout-drift.md)) | One Argo CD per cell delivers. A rollout controller in each cell decides the order: it assigns a version to its clusters within an in-flight limit, ring by ring. One rollout file in Git is the gate for the whole fleet. | Blast radius is one cell for delivery and one ring for a release. No component has to reach all 300 clusters. |
| **Configuration and drift** ([0003](adr/0003-delivery-rollout-drift.md)) | Desired state is in Git. A cluster gets every profile its labels match (provider, site, ring, environment). Drift is corrected automatically everywhere: Argo CD for what runs in a cluster, Cluster API for its shape, node replacement for the OS, a scheduled plan for the foundation. | Report-only drift survives longest where it matters most. Nobody has write access to production except through Git. |
| **Connectivity and identity** ([0004](adr/0004-connectivity-identity-secrets.md)) | Two Direct Connect links per data center into a Transit Gateway, one IP plan, gateways between clusters, no fleet-wide mesh. Workloads get AWS access by token federation on-prem and Pod Identity on EKS; teams only see a service account. Secrets come from AWS Secrets Manager through External Secrets. | No stored keys. A mesh across 300 clusters is one shared failure domain. |
| **Capacity and placement** ([0005](adr/0005-placement-burst-failover.md), [0006](adr/0006-team-interface.md)) | One file per service states needs: capacity class, latency, data location, failover tier. The platform matches needs to cluster labels. Tiers: *warm* (a small live copy in AWS that takes real traffic, weighted DNS shifts load), *ready* (deployed, scaled to zero), *on-prem only* (default). | Teams never name a cluster, so workloads can move. The failover path carries traffic every day. The platform does not move data: stateful services pick one of four stated patterns. |

**The network between the two sides.** Each data center has two Direct Connect links into one Transit Gateway that every region's VPCs attach to. Routes are exchanged with BGP over one non-overlapping IP plan, pod ranges included. Traffic between clusters goes through gateways; there is no mesh across the fleet. The links are encrypted on top, because Direct Connect is not encrypted by default.

<p align="center"><img src="adr/img/0004-network.png" alt="Network between on-prem and AWS" width="620"></p>

**Create and decommission.** A cluster is created by a pull request that adds its definition and labels. The cell's Cluster API builds it, Argo CD registers it, and its profiles deliver the baseline. Decommission is two reviewed changes: first take it out of placement and mark it for deletion, then remove the definition. An admission policy rejects any other delete.

## The scenario

Every change uses the same four **rings**, which cut across all cells: 3 canaries, then 12, 75 and 210 clusters ([0007](adr/0007-scenario.md)).

**A critical CVE in 14 days.** The rollout sets a higher in-flight limit: 2 clusters per data center cell and 3 per region cell, 21 at once. At up to 6 hours per cluster (assumption A4) the plan is: ring 0 on day 1, ring 1 on day 3, ring 2 on days 5 to 6, ring 3 on days 8 to 12, each ring followed by a soak, and two days of buffer. Promotion to the next ring is a reviewed change to the gate, allowed only when every cell reports the ring soaked healthy and no fleet alert fires. A Kubernetes version does not roll back; a bad one is halted and fixed forward.

**A bad add-on.** It goes one cluster at a time with a failure budget of one. The canary turns unhealthy, its cell halts, withdraws assignments that have not started and assigns the previous version back. The fleet alert sets the freeze flag in Git, so no cell starts anything and the gate cannot move. Exposure: at most the 3 canaries (1%); 15 clusters (5%) if the fault only shows after ring 1.

**Twelve on-prem clusters unreachable.** Silence is never counted as failure or as success. A cluster that is unreachable before its turn is parked: it does not use the failure budget and does not block its ring. One that goes silent mid-upgrade keeps its slot until it reports. Parked clusters catch up when they return; if one can no longer make the deadline, an alert fires and the miss is recorded as an exception with an owner.

## Focus areas

| | How the design answers it |
|---|---|
| **Resiliency and blast radius** | Nine independent cells. Rings and a per-cell failure budget bound a bad release. Controllers fail closed: with the gate frozen, nothing new starts. Cells have deletion protection and state snapshots. |
| **Scalability of the management plane** | A cell manages 20 or 60 clusters regardless of fleet size. Growth is another cell from the same template. Nothing central is in the path of a cluster change except Git. |
| **Observability** | Every cell exports rollout progress, versions, drift and health to one metrics store. One dashboard is the fleet view; alerts name the cell and cluster. No central inventory to keep in sync. |
| **Security and consistency** | One baseline profile for every cluster on both sides, enforced by admission policy. No production write access except Git; break-glass expires and alerts. Short-lived credentials only. Audit trail: Git history, the controllers' assignment log, Kubernetes audit logs. |
| **Operability and day-2** | Every operation is a reviewed change or a recorded action: start, promote, freeze, exception, decommission ([0008](adr/0008-fleet-visibility-operations.md)). Node drains always finish: generated disruption budgets, drain timeouts, an alert for a stuck cluster. The management plane upgrades cell by cell. |

## The prototype

The rollout controller ([0009](adr/0009-prototype-scope.md)), built with kubebuilder. Two resource kinds: `Rollout` (the gate and the rules) and `FleetCluster` (one record per cluster). The rules are one pure function, `Plan`, in `internal/rollout`, tested with plain values; the controller reads state, calls `Plan` and writes the result. It logs JSON to STDOUT and serves metrics on `/metrics`.

`make demo` runs the real controller against a local API server with 300 simulated clusters and an injected clock, and checks the three scenes above: the upgrade finishes inside 14 simulated days, the bad add-on reaches 1 cluster, the 12 unreachable clusters are parked and catch up.

**Workflow.** Trunk-based: one short-lived branch and one small pull request per change, squash-merged, signed commits ([CONTRIBUTING.md](../CONTRIBUTING.md)). CI runs lint, tests, the demo, a server-side dry-run of the deployment, and an end-to-end run in a throwaway cluster. Every pull request is also reviewed by an agent against [REVIEW.md](../REVIEW.md); a person reads and merges.

## Limits and open points

- **Simulated:** no real clusters. The demo is one cell, so it does not show nine cells in step or the promotion check.
- **Not built:** the fleet freeze job, the promotion check, resuming a halted rollout, parking by label.
- **Assumed, not measured:** 6 hours per cluster; that each site can drain the clusters in flight without losing service.
- **Known trade-offs:** on-prem workloads lose AWS credentials during a long link outage; Git is in the path of every change; immutability on Ubuntu is policy, not a property of the OS; reinstall-based node upgrades make local-disk data services rebuild a replica per node.
