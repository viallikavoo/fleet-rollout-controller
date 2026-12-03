# 0007: The scenario, end to end

Status: proposed, 3 Dec 2026

Builds on [0001](0001-cluster-lifecycle.md) (how a cluster is upgraded), [0002](0002-management-plane.md) (cells) and [0003](0003-delivery-rollout-drift.md) (rollout rules).

## Context
300 clusters: 120 on-prem in 6 data centers (20 each), 180 on EKS in 3 regions (60 each). Three things happen:
1. A critical Kubernetes CVE: control plane and nodes must be upgraded within 14 days.
2. A bad add-on release must be stopped before it reaches more than a small share of clusters.
3. 10% of the on-prem clusters (12) are temporarily unreachable.

## Rings
Every ring mixes on-prem and cloud. No ring holds a whole data center or region.

| Ring | Clusters | Share | Purpose |
|---|---|---|---|
| 0 | 3 | 1% | Canary: one on-prem, two cloud |
| 1 | 12 | 4% (5% cumulative) | Early: at least one per site |
| 2 | 75 | 25% | Broad |
| 3 | 210 | 70% | The rest |

A cluster's ring is a label. All change types use the same rings: Kubernetes versions, node images, add-ons, policies.

## 1. The CVE upgrade in 14 days
What is rolled out: a new Kubernetes version and node image. The rollout controller assigns it per cluster; the cluster's cell upgrades the control plane, then replaces nodes one at a time (0001).

Numbers, from assumption A4 (one cluster takes up to 6 hours):
- In-flight limit for this rollout: 2 clusters per data center, 3 per AWS region. That is 21 at once.
- A data center then does up to 8 clusters a day, a region up to 12.

| Days | Step |
|---|---|
| 1 | Ring 0: 3 clusters |
| 2 | Soak. Check the fix itself, not only the version number. |
| 3 | Ring 1: 12 clusters |
| 4 | Soak |
| 5 to 6 | Ring 2: 75 clusters |
| 7 | Soak |
| 8 to 12 | Ring 3: 210 clusters. The regions set the pace: about 47 clusters each at 12 a day. |
| 13 to 14 | Buffer: parked clusters and exceptions |

The default in-flight limit is one cluster at a time (0003). One at a time cannot meet 14 days at 6 hours per cluster, so this rollout sets a higher fixed limit.

If a ring fails its gates, the rollout halts (0003). A Kubernetes version does not roll back: the fix is rolled forward, or the cluster is replaced.

## 2. The bad add-on
What is rolled out: a new add-on version, at the default pace of one cluster at a time, with a failure budget of one.

| Step | What happens |
|---|---|
| 1 | Ring 0, first cluster gets the version. Its health checks fail. |
| 2 | The failure budget is reached. The rollout halts. |
| 3 | Assignments that have not started are withdrawn. No other cluster gets the version. |
| 4 | The previous version is assigned back to the affected cluster. |

Exposure: 1 cluster of 300. If the fault only shows during soak, exposure is ring 0 (3 clusters) or rings 0 and 1 (15 clusters, 5%, assumption A2). A fault that shows later is limited by the failure budget and the in-flight limit.

## 3. Twelve on-prem clusters unreachable
Unreachable means the global layer cannot see them. Their workloads keep running (assumption A7).

Two cases, depending on when a cluster became unreachable:
- **Not yet assigned the new version:** the controller parks it. Parked is not failed: it does not use the failure budget and does not block the ring. The rollout continues with the other clusters.
- **Already assigned, upgrading or in soak:** its health is unknown, so it cannot count as healthy. Its ring does not complete until the cluster reports again. Silence is never counted as a failure and never as success. If it lasts past a set time an alert fires and an operator decides: wait, record an exception, or halt.

For parked clusters:
- When a cluster returns it gets the current assignment and upgrades, within the in-flight limit.
- After a halt, a returning cluster gets nothing new.
- Parked clusters count against the deadline. The inventory shows them as overdue.

For the CVE: twelve clusters in one data center need about 36 hours at two at a time. They must be back by day 12 to finish in time. If they are not:
- An alert fires when a parked cluster can no longer finish before the deadline.
- The exposure is reduced another way until the cluster is patched (for example by limiting access to it at the network edge).
- The missed deadline is recorded as an exception with an owner and a date.

## How the focus areas show up
| Focus area | In this scenario |
|---|---|
| Resiliency and blast radius | Rings; failure budget; in-flight limit; halt withdraws pending work; a cell failure touches one site |
| Scalability of the management plane | Nine cells upgrade their own clusters in parallel |
| Observability and fleet-wide visibility | Progress, parked and overdue clusters, and exposure are fleet metrics |
| Security and consistency | One rollout path for every change type, on-prem and cloud; the CVE has a tracked deadline |
| Operability and day-2 | Halt, resume, park and exceptions are explicit operations |

## Open checks
- Real upgrade times per cluster, on-prem and on EKS.
- Whether each site has the spare capacity to replace nodes at this pace (assumption A5).
