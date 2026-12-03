# Fleet platform design

300 Kubernetes clusters: 120 on bare metal in 6 data centers, 180 on EKS in 3 AWS regions. Each decision has a record (ADR) with the options that were scored.

![Architecture: teams, Git, nine cells and 300 clusters](img/design-architecture.png)

## How it works

- **Git** holds the desired state of the fleet, and one rollout file that acts as the gate for every change.
- **Nine cells.** A cell is one management cluster for one site: one per data center and one per AWS region. It runs Argo CD, Cluster API and the rollout controller for the clusters at its site.
- **Cluster API** builds and upgrades every cluster: Metal3 with Ubuntu on bare metal, EKS in AWS. A node change is a new image, and nodes are replaced.
- **Application teams** write one file per service that states what it needs. The platform chooses the clusters and deploys it.
- **A cell failure** pauses changes at one site. Workloads keep running.

## The five areas

| Area | Decision | ADR |
|---|---|---|
| Cluster lifecycle | OpenTofu owns what outlives a cluster: accounts, networks and the nine cells. Cluster API owns the clusters, with one interface on both sides. Decommission is two reviewed changes. | [0001](adr/0001-cluster-lifecycle.md), [0002](adr/0002-management-plane.md) |
| Workload delivery | Argo CD in each cell delivers. The rollout controller in each cell sets the order: ring by ring, a set number of clusters at a time. One rollout file in Git is the gate for the fleet. | [0003](adr/0003-delivery-rollout-drift.md) |
| Configuration and drift | One file per cluster in Git; profiles are applied by label. Drift is corrected automatically. Changes to production go through Git. | [0003](adr/0003-delivery-rollout-drift.md) |
| Connectivity and identity | Two Direct Connect links per data center into a Transit Gateway. Short-lived credentials: token federation on-prem, Pod Identity on EKS. Secrets come from AWS Secrets Manager. | [0004](adr/0004-connectivity-identity-secrets.md) |
| Capacity and placement | Service needs are matched to cluster labels. Three failover tiers per service: warm (a small live copy in AWS), ready (deployed, scaled to zero), on-prem only. | [0005](adr/0005-placement-burst-failover.md), [0006](adr/0006-team-interface.md) |

## Network between data centers and AWS

![Network between data centers and AWS](img/design-network.png)

## From a rollout file to an upgraded cluster

1. A person merges a Rollout file: the target version, the limits, and the highest ring that may go.
2. In each cell the rollout controller picks the next clusters and sets the version on their records.
3. The cell applies it: Cluster API upgrades the control plane and then replaces the nodes; Argo CD delivers an add-on.
4. The cell reports each cluster's version and health. A cluster that stays healthy counts as done.
5. When every cell reports the ring healthy for the soak time, a reviewed change raises the gate to the next ring.

## The scenario

All changes use four rings that cut across the cells: 3 canaries, then 12, 75 and 210 clusters ([0007](adr/0007-scenario.md)).

![Ring sizes and the 14-day timeline](img/design-cve.png)

- **Critical CVE in 14 days.** 21 clusters upgrade at once: 2 per data center cell, 3 per region cell. Each ring soaks for a day. Two days are kept as buffer. A Kubernetes version is fixed forward.
- **Bad add-on.** One cluster at a time, with a failure budget of one. The canary turns unhealthy, its cell halts, pending clusters are withdrawn and the previous version is put back. Exposure: 3 of 300 at ring 0, 15 after ring 1.
- **12 clusters unreachable.** A cluster that stops reporting is treated as unknown. Before its turn it is parked and the ring continues. During its upgrade it keeps its place until it reports. Parked clusters upgrade when they return.

## Focus areas

| Focus area | How the design answers it |
|---|---|
| Resiliency and blast radius | Nine independent cells. Rings and a failure budget bound a release. With the gate frozen, new work waits. |
| Scalability of the management plane | A cell manages 20 or 60 clusters whatever the fleet size. Growth is another cell from the same template. |
| Observability | Every cell sends metrics to one store. One dashboard shows rollout progress, versions, parked clusters and drift. |
| Security and consistency | One baseline profile on both sides. Production changes go through Git. Credentials are short-lived. Git and the controllers keep the audit trail. |
| Operability and day-2 | Each operation is a reviewed change ([0008](adr/0008-fleet-visibility-operations.md)). Node drains have a time limit. Cells are upgraded one by one. |

## Prototype and workflow

- **Prototype:** the rollout controller ([0009](adr/0009-prototype-scope.md)), built with kubebuilder. Two resource kinds: Rollout (the gate) and FleetCluster (one record per cluster). The rules are one pure function, `Plan()`. It logs JSON to STDOUT and serves metrics.
- **Demo:** `make demo` runs the controller with 300 simulated clusters and a clock it can move forward. The upgrade finishes on day 9 of 14, the bad add-on reaches 1 cluster, and the 12 unreachable clusters are parked and catch up.
- **Workflow:** trunk-based, one small pull request per change, squash merge, signed commits. CI runs lint, tests, the demo, a server-side deploy dry-run and an end-to-end run in kind. An agent reviews every pull request; a person reads and merges.

## Scope

- **Simulated:** the 300 clusters. The demo runs one cell.
- **Remaining work:** the fleet freeze job, the promotion check, resuming a halted rollout, creating cluster records from cluster files.
- **Assumed:** 6 hours per cluster; each site can drain the clusters in flight.
- **Trade-offs:** every change depends on Git; during a long link outage on-prem workloads cannot renew AWS credentials; on Ubuntu, immutability is a rule the platform enforces.

A printable version is in [design.pdf](design.pdf).
