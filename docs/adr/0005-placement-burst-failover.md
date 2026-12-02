# 0005: Placement, burst and failover

Status: proposed, 2 Dec 2026

## Context
App teams should not choose a cluster, region or provider. Capacity on-prem is fixed and owned; capacity in AWS is elastic but not guaranteed on demand.

## Decision
- **Placement:** teams state intent (capacity class, regions or latency, data location). The platform matches it to cluster labels with Argo CD ApplicationSets.
- **Burst and failover:** services run active on both sides. Steady load runs on-prem. A warm minimum runs in EKS and scales out on demand. DNS health checks shift traffic.
- **Rules:**
  - Stateless services fail over automatically.
  - Stateful services stay with their data. Each states its own recovery time and data-loss targets.
  - Cloud capacity for the critical baseline is reserved.

## Placement
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| Teams name the clusters | 2 | 3 | 3 | 3 | 2 | 13 / 25 |
| **Intent matched to cluster labels** | 4 | 4 | 4 | 4 | 4 | 20 / 25 |
| A multi-cluster scheduler (Karmada, Open Cluster Management) | 4 | 3 | 4 | 3 | 2 | 16 / 25 |
| Labels plus a cross-cluster job queue for batch and GPU work | 4 | 4 | 4 | 4 | 3 | 19 / 25 |

A scheduler is another control plane with access to every cluster. A job queue across clusters (MultiKueue, beta) can be added later for batch and GPU work.

## Burst and failover
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| On-prem sized for peak, cloud as cold standby | 3 | 3 | 3 | 4 | 4 | 17 / 25 |
| **Active on both sides, warm minimum in cloud, DNS health checks** | 5 | 4 | 4 | 4 | 3 | 20 / 25 |
| Cloud first, on-prem for fixed workloads only | 4 | 4 | 4 | 4 | 4 | 20 / 25 |

Active on both sides means the failover path carries real traffic every day. Cloud first scores the same but leaves owned hardware idle.

## Consequences
- Placement happens at deploy time. It does not rebalance on its own when capacity changes.
- A warm minimum in the cloud costs money all the time.
- Failover is only as good as each service's data story; the platform does not move state.
- DNS failover is not instant: it follows health-check intervals and record lifetimes.

## Open checks
- Route 53 health checks against on-prem endpoints.
- How much cloud capacity to reserve.
