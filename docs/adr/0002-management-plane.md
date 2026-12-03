# 0002: Management plane layout

Status: accepted, 2 Dec 2026

## Context
Cluster API and delivery tooling run in management clusters. If one is down, its workload clusters keep running but cannot be changed and failed nodes are not replaced. A bad change in one can actively damage every cluster it manages.

## Decision
- **Nine cells:** one slim, long-running management cluster per data center (6) and per AWS region (3, on EKS).
- **Thin global layer:** Git (including the rollout gate), central metrics and alerts, and a small fleet freeze job. There is no global cluster: the rollout controller runs in each cell ([0003](0003-delivery-rollout-drift.md)).
- Cells are built from one template. Management-plane changes roll out cell by cell.
- Cell state that is not in Git (cluster certificates, credentials, machine-to-server mapping) is snapshotted to object storage.
- **Deletion protection:** an admission policy rejects deletes of Cluster objects and their namespaces unless explicitly annotated. No human delete rights. Argo CD pruning is off for cluster objects. Decommission is a two-step reviewed change.

## Options
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| One central | 1 | 1 | 5 | 2 | 3 | 12 / 25 |
| Two (on-prem, cloud) | 2 | 2 | 4 | 2 | 3 | 13 / 25 |
| Three regional | 3 | 3 | 3 | 3 | 3 | 15 / 25 |
| Six (data centers paired) | 4 | 4 | 3 | 4 | 3 | 18 / 25 |
| **Nine (one per site)** | 5 | 5 | 2 | 4 | 3 | 19 / 25 |

Nine wins on blast radius (one site) and scale (add a cell). Each on-prem cell sits next to the servers it provisions. Six is cheaper but makes a cell depend on a link between two data centers.

## Consequences
- Nine clusters to keep identical: one template, all in Git.
- No single place to look: fleet visibility comes from central metrics and dashboards.
- A cell outage stops changes and node replacement for one site only.
- Later option: disposable cells rebuilt from Git and backup.

## Open checks
- Backup and restore steps for Metal3 server records.
- Whether Cluster API has built-in deletion protection.
