# 0006: What app teams submit

Status: accepted, 3 Dec 2026

## Context
Teams should deploy the same way everywhere, without knowing which cluster, region or provider runs their workload.

## Decision
One file per service in Git. The platform expands it into everything else.

```yaml
name: bid-ranker
image: registry.example/ads/bid-ranker:1.4.2
size: { cpu: 2, memory: 4Gi, replicas: { min: 20, max: 200 } }
capacityClass: cpu-fast          # or gpu-a100, general
latency: low                     # optional: needs to be close to its users
dataResidency: eu                # optional: a legal rule on where data may live
dataLocation: kafka-bids         # run next to this data
failover: warm                   # warm, ready, or none (default)
```

- The platform adds deployments, autoscaling, routing, identity, telemetry and alerts.
- Placement and the failover tier come from the file's intent ([ADR 0005](0005-placement-burst-failover.md)).
- Teams see status on the fleet dashboard and in their cell's Argo CD.
- Teams state needs, never places. They do not name a cluster, site, region or provider. Needs they can state: capacity class, data location, data residency, latency. The platform turns needs into a location and can move a workload later without the team changing its file. A real exception goes through the platform team.

## Options
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| Raw manifests per cluster | 2 | 2 | 2 | 2 | 2 | 10 / 25 |
| **One file per service in Git** | 4 | 4 | 4 | 4 | 5 | 21 / 25 |
| A custom platform API (a Workload resource) | 4 | 3 | 4 | 4 | 3 | 18 / 25 |
| A developer portal on top of the file | 4 | 4 | 5 | 4 | 3 | 20 / 25 |

A custom API gives validation and status in the cluster but is an API to build and version. A portal can be added later as a front door; it does not replace the file.

## Consequences
- Nothing new to run: the file is rendered by the same GitOps path as everything else.
- The file format is a contract; changing it needs versioning.
- Validation happens in CI, not in the cluster.
