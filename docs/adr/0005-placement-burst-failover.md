# 0005: Placement, burst and failover

Status: accepted, 3 Dec 2026

## Context
App teams should not choose a cluster, region or provider. Capacity on-prem is fixed and owned; capacity in AWS is elastic but not guaranteed on demand.

## Decision
- **Placement:** teams state intent (capacity class, regions or latency, data location). The platform matches it to cluster labels with Argo CD ApplicationSets.
- **Burst and failover by tier.** Each service picks a tier in its service file. The default is on-prem only.

| Tier | What runs in AWS | Use for |
|---|---|---|
| Warm | A small live copy (about 5 to 10% of normal size) that takes real traffic | Services that must survive a site failure or absorb peaks |
| Ready | Deployed and configured, scaled to zero | Services that can wait a few minutes to start |
| On-prem only | Nothing | Services tied to on-prem data, batch jobs, internal tools |

- **Traffic for the warm tier:** weighted DNS. A small fixed share always goes to the cloud copy, so that path carries real traffic every day. When on-prem nears capacity the weights shift towards the cloud and the copy scales out. Health checks remove a failed side.
- **Cloud capacity** for the warm tier is reserved. The cost of the warm tier is shown per team.

## How a placement is decided
A small job, the placer, turns a service file into a placement. It runs on the fleet repository when a service file changes.

1. **Filter.** Keep the clusters whose labels match the needs: capacity class, data location, data residency, latency.
2. **Check room.** Drop clusters without free capacity for their share. Free capacity per capacity class comes from the central metrics ([0008](0008-fleet-visibility-operations.md)).
3. **Choose and split.** Pick enough clusters, on at least two sites, to hold the minimum replicas, and split the replicas evenly. Each cluster's autoscaler works inside its share. For the warm tier, add one cluster in AWS with a small minimum.
4. **Write it to Git.** The result is the service's placement file. Argo CD delivers the service to exactly those clusters. An example is in [examples/fleet-config/placements](../../examples/fleet-config/placements).

- If the needs do not fit, the pull request fails and says which need is short and by how much.
- A placement is stable. It changes when the service file changes, when a cluster is added or removed, or when an operator asks. Nothing rebalances by itself.
- **Burst is a threshold.** A job watches on-prem use per capacity class. When it stays above a set level, the job raises the AWS share in the weighted DNS step by step, and the warm copy scales out on its own autoscaler. When use falls, it steps back. Reserved AWS capacity is the ceiling.

The placer and the burst job are design only; neither is built.

## Stateful workloads
The platform does not move data. A data-backed service picks one pattern and states where its data lives, how long it can be down and how much data it can lose.

| Pattern | If the site fails |
|---|---|
| Stay put, with backups to object storage | Down until the site returns or the backup is restored |
| Copy continuously to a second site | The copy is promoted in a deliberate step; a short window of data may be lost |
| Each site owns its own data; only summaries cross | Only that site's share is affected |
| A managed, self-replicating cloud service | The provider handles it |

The platform provides: the same kinds of storage on both sides, backups, placement of stateless parts next to their data, a published bandwidth and latency budget between sites, and a promote step that blocks the old primary first. Bulk data does not cross the link.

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
- The warm tier costs money all the time, so it is opt-in and visible per team.
- DNS reacts in minutes. A sudden spike is absorbed first by headroom on-prem. Overflow at the gateways is a later option for faster reaction.
- Failover is only as good as each service's data story; the platform does not move state.

## Open checks
- Route 53 health checks against on-prem endpoints.
- How much cloud capacity to reserve.
