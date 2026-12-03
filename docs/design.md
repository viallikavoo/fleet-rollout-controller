# Fleet platform design

## Context

The fleet is 300 Kubernetes clusters: 120 on bare metal in 6 data centers and 180 on EKS in 3 AWS regions. Application teams should be able to deploy without choosing a cluster, a site or a provider. This document describes how the fleet is built, changed and operated. Every decision has a record (ADR) with the options that were scored.

**Goals**

- Clusters are created, upgraded and retired the same way on both sides.
- A faulty change that shows in the first two rings reaches at most 5% of the fleet.
- A failure in the management layer stays at one site, and workloads keep running.
- Teams state what a service needs; the platform decides where it runs.

**Non-goals**

- A second cloud provider.
- Moving application data between sites: each service chooses its own data pattern.
- One service mesh across all 300 clusters.

## The design

![Architecture: teams, Git, nine cells and 300 clusters](img/design-architecture.png)

- **Git** holds the desired state of the fleet, and one rollout file that acts as the gate for every change.
- **Nine cells.** A cell is one management cluster for one site: one per data center and one per AWS region. It runs Argo CD, Cluster API and the rollout controller for the 20 or 60 clusters at its site.
- **Cluster API** builds and upgrades every cluster: Metal3 with Ubuntu on bare metal, EKS in AWS. A node change is a new image, and nodes are replaced.
- **Application teams** write one file per service that states what it needs. A placer picks the clusters and Argo CD deploys it.
- **If a cell fails,** changes pause at that one site. Workloads keep running.

## Cells and rings

![Nine cells as columns and four rings as bands](img/design-cells.png)

A **cell** is where a cluster lives. A **ring** is when it gets a change. Every change goes out in four rings that cut across the cells: 3 canaries, then 12, 75 and 210 clusters. A ring must stay healthy for a set time (the soak) before the next one starts.

## Decisions

| Area | Decision | ADR |
|---|---|---|
| Cluster lifecycle | OpenTofu owns what outlives a cluster: accounts, networks and the nine cells. Cluster API owns the clusters, with one interface on both sides. A cluster is created by a pull request and retired by two reviewed changes. | [0001](adr/0001-cluster-lifecycle.md), [0002](adr/0002-management-plane.md) |
| Workload delivery | Argo CD in each cell delivers. The rollout controller in each cell decides the order: ring by ring, a set number of clusters at a time. One rollout file in Git is the gate for the whole fleet. | [0003](adr/0003-delivery-rollout-drift.md) |
| Configuration and drift | One short file per cluster in Git. Profiles are applied by label. Drift is corrected automatically, and production changes only go through Git. | [0003](adr/0003-delivery-rollout-drift.md) |
| Connectivity and identity | Two private links per data center into a Transit Gateway in each region. Workloads get short-lived credentials. Secrets come from AWS Secrets Manager. | [0004](adr/0004-connectivity-identity-secrets.md) |
| Capacity and placement | A placer matches service needs to cluster labels and free capacity, and writes the placement to Git. Each service picks a failover tier: warm (a small live copy in AWS), ready (deployed, scaled to zero) or on-prem only. | [0005](adr/0005-placement-burst-failover.md), [0006](adr/0006-team-interface.md) |

## Network between data centers and AWS

![Network between data centers and AWS](img/design-network.png)

## How a change rolls out

1. A person merges a Rollout file: the target version, the limits, and the highest ring that may go.
2. In each cell the rollout controller picks the next clusters and sets the version on their records.
3. The cell applies it. Cluster API upgrades the control plane, then replaces the nodes. Argo CD delivers an add-on.
4. The cell reports each cluster's version and health. A cluster that stays healthy counts as done.
5. When the ring has stayed healthy for the soak time, a reviewed change raises the gate to the next ring.

## The scenario

![Ring sizes and the 14-day timeline](img/design-cve.png)

- **A critical CVE in 14 days.** 21 clusters upgrade at once: 2 per data center cell and 3 per region cell. Each ring soaks for a day, and two days are kept as buffer. A Kubernetes version is fixed forward, not rolled back.
- **A bad add-on.** It goes one cluster at a time. The first canary turns unhealthy, so its cell halts and the fleet is frozen in Git. Clusters that had not started are withdrawn and the previous version is put back. If the fault shows at ring 0, at most 3 of 300 clusters are affected; if it shows by the end of the soak of ring 1, at most 15.
- **12 on-prem clusters unreachable.** A cluster that stops reporting is treated as unknown: not done, not broken. Before its turn it is parked and the others continue. During its upgrade it keeps its place until it reports. Parked clusters upgrade when they return.

## Alternatives considered

| Decision | Chosen | Considered | Why |
|---|---|---|---|
| Cluster lifecycle | OpenTofu foundation + Cluster API | Terraform only; separate tools per side | It reconciles continuously and gives one interface on both sides. |
| Management plane | Nine cells, one per site | One central; three regional; six paired | A failure stays at one site, and each cell sits next to its servers. |
| Delivery | Argo CD per cell | One central Argo CD; Flux in every cluster | The cell already holds cluster access; the fleet view comes from metrics. |
| Rollout order | A controller per cell and one gate in Git | One controller above all cells; a pointer per ring | Each cell works alone, and a rollout can halt inside a ring. |
| Node OS on bare metal | Ubuntu and kubeadm, with immutable rules | Talos; Flatcar | It is the path Metal3 documents. Both others stay pilot candidates. |
| Workload identity | Token federation | Stored keys; SPIFFE/SPIRE | Short-lived credentials, with nothing extra to run. |
| Placement | Needs matched to cluster labels | Teams name clusters; a multi-cluster scheduler | Workloads can move, and no extra control plane reaches every cluster. |

## The five focus areas

| Focus area | How the design answers it |
|---|---|
| Resiliency and blast radius | Nine independent cells. Rings and a failure budget limit how far a release goes. With the gate frozen, new work waits. |
| Scalability of the management plane | A cell manages 20 or 60 clusters whatever the fleet size. Growth is another cell from the same template. |
| Observability | Every cell sends metrics to one store. One dashboard shows rollout progress, versions, parked clusters and drift. |
| Security and consistency | The same profiles apply on both sides. Production changes go through Git. Credentials are short-lived. |
| Operability and day-2 | Starting, promoting, stopping and retiring are reviewed changes ([0008](adr/0008-fleet-visibility-operations.md)). Node drains have a time limit. |

## Prototype and workflow

- **Prototype:** the rollout controller ([0009](adr/0009-prototype-scope.md)), built with kubebuilder. It reads two kinds of objects, Rollout (the gate) and FleetCluster (one record per cluster). All rules are in one pure function, `Plan()`. It logs JSON to STDOUT and serves metrics.
- **Demo:** `make demo` runs the controller against 300 simulated clusters with a clock it moves forward. The upgrade finishes on day 9 of 14, the bad add-on reaches 1 cluster, and the 12 unreachable clusters are parked and catch up.
- **Workflow:** trunk-based, one small pull request per change, squash merge, signed commits. CI runs lint, tests, the demo, a build, a deploy dry-run and an end-to-end run. An agent reviews every pull request; a person reads and merges.

## Trade-offs, assumptions and scope

- **Trade-offs:** every change depends on Git, so if Git is unreachable, changes wait. In a long link outage, on-prem workloads cannot renew AWS credentials. Node upgrades reinstall the server, so a service on local disks rebuilds one replica per node.
- **Assumed, not measured:** a cluster upgrade takes up to 6 hours; a site can drain 2 or 3 clusters at once. A fault that only shows after ring 1 is limited by the failure budget, not by the 5%.
- **Built:** the rollout controller, its tests, metrics, CI and the demo. The 300 clusters, their upgrades and their health reports are simulated, and the demo runs one cell.
- **Remaining work:** the fleet freeze job, the promotion check, a check that the gate was refreshed from Git, a limit per cell, cluster records generated from cluster files, and the placer.

A printable version is in [design.pdf](design.pdf).
