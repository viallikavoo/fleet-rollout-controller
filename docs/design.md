# Fleet platform design

300 Kubernetes clusters: 120 on bare metal in 6 data centers, 180 on EKS in 3 AWS regions.

## Goals

- **One way to run 300 clusters:** build, upgrade and deliver the same way on bare metal and in AWS
- **A bad change stops early:** at most 5% of the fleet sees a faulty release
- **A failure stays at one site:** and workloads keep running while it lasts

## Architecture

![Architecture: teams, Git, nine cells and 300 clusters](img/design-architecture.png)

- **One cell, one site:** a cell failure pauses changes at that site
- **Workloads keep running:** clusters run without their cell
- **Growth:** add a cell from the same template

## Cells and rings

![Nine cells as columns and four rings as bands](img/design-cells.png)

## The five areas

| Area | Decision | ADR |
|---|---|---|
| Cluster lifecycle | OpenTofu: foundation and the nine cells · Cluster API: every cluster · nodes replaced with a new image | [0001](adr/0001-cluster-lifecycle.md), [0002](adr/0002-management-plane.md) |
| Workload delivery | Argo CD per cell delivers · rollout controller per cell sets the order · one rollout file in Git is the gate | [0003](adr/0003-delivery-rollout-drift.md) |
| Configuration and drift | one file per cluster in Git · profiles by label · drift corrected automatically | [0003](adr/0003-delivery-rollout-drift.md) |
| Connectivity and identity | 2 × Direct Connect per data center · Transit Gateway · short-lived credentials | [0004](adr/0004-connectivity-identity-secrets.md) |
| Capacity and placement | needs matched to cluster labels · failover tiers: warm, ready, on-prem only | [0005](adr/0005-placement-burst-failover.md), [0006](adr/0006-team-interface.md) |

## Alternatives considered

| Decision | Chosen | Considered | Why |
|---|---|---|---|
| Cluster lifecycle | OpenTofu foundation + Cluster API | Terraform only · separate tools per side | reconciles continuously; one interface on both sides |
| Management plane | nine cells, one per site | one central · three regional · six paired | a failure stays at one site; each cell sits next to its servers |
| Delivery | Argo CD per cell | one central Argo CD · Flux in every cluster | the cell already holds cluster access; one fleet view from metrics |
| Rollout order | a controller per cell + one gate in Git | one controller above all cells · a pointer per ring | each cell works alone; a rollout can halt inside a ring |
| Node OS on bare metal | Ubuntu, kubeadm, immutable rules | Talos · Flatcar | the path Metal3 documents; both others stay pilot candidates |
| Network | 2 × Direct Connect, Transit Gateway, gateways | VPN only · one mesh across the fleet | private capacity; a fleet-wide mesh is one shared failure domain |
| Workload identity | token federation | stored keys · SPIFFE/SPIRE | short-lived credentials with nothing extra to run |
| Placement | needs matched to cluster labels | teams name clusters · a multi-cluster scheduler | workloads can move; no extra control plane with access to every cluster |

## Network between data centers and AWS

![Network between data centers and AWS](img/design-network.png)

- **Workload identity:** token federation on-prem, Pod Identity on EKS
- **Secrets:** External Secrets, from AWS Secrets Manager
- **Cluster to cluster:** traffic goes through gateways

## From a rollout file to an upgraded cluster

![Five steps from a rollout file to an upgraded cluster](img/design-flow.png)

## Scenario: critical CVE in 14 days

![Ring sizes and the 14-day timeline](img/design-cve.png)

- **21 at once:** 2 per data center cell, 3 per region cell
- **6 hours per cluster:** assumed: control plane, then nodes
- **Demo: day 9 of 14:** 300 simulated clusters

## Scenario: bad add-on, and 12 unreachable clusters

![A bad add-on in five steps; two cases for a cluster that stops reporting](img/design-events.png)

- **Counted as unknown:** a silent cluster leaves the failure budget untouched
- **Catch-up:** returning clusters upgrade within the limit
- **Demo:** 1 of 300 reached; 12 parked, then done

## Focus areas

| Focus area | How the design answers it |
|---|---|
| Resiliency and blast radius | nine independent cells · rings and a failure budget bound a release · frozen gate: new work waits |
| Scalability of the management plane | a cell manages 20 or 60 clusters at any fleet size · growth is another cell |
| Observability | every cell sends metrics to one store · one dashboard: progress, versions, parked, drift |
| Security and consistency | the same profiles on both sides, applied by label · production changes go through Git · short-lived credentials |
| Operability and day-2 | each operation is a reviewed change ([0008](adr/0008-fleet-visibility-operations.md)) · node drains have a time limit · cells upgraded one by one |

## Prototype and workflow

- **Rollout controller:** built with kubebuilder; the rules are one pure function, Plan() ([0009](adr/0009-prototype-scope.md))
- **Signals:** JSON logs on STDOUT, 5 metrics on /metrics
- **make demo:** 300 simulated clusters: done on day 9 of 14, 1 of 300 exposed, 12 parked then done

- **Trunk-based:** one small pull request per change, squash merge, signed commits
- **CI:** lint, tests, demo, deploy dry-run, end-to-end in kind
- **Review:** an agent reviews every pull request; a person reads and merges

## Trade-offs

- **Git is in every change:** if Git is unreachable, changes wait; workloads keep running
- **On-prem depends on AWS for credentials:** in a long link outage, on-prem workloads cannot renew them
- **Node upgrades reinstall the server:** a service on local disks rebuilds one replica per node

## Assumptions

- **6 hours per cluster:** control plane and nodes; not measured
- **Drain capacity:** a site can drain 2 or 3 clusters at once; not verified
- **"A small share":** 5% of the fleet: the first two rings, 15 clusters

## Scope

- **Simulated:** the 300 clusters, their upgrades and their health reports; the demo runs one cell
- **Remaining work:** freeze job, promotion check, resume after a halt, cluster records from cluster files
- **Built:** the rollout controller, its tests, metrics, CI and the demo

A printable version is in [design.pdf](design.pdf).
