# Assumptions

Confirmed by the owner on 2 Dec 2026. The case says: "make a reasonable assumption and be ready to explain it."

| ID | Assumption | Value |
|---|---|---|
| A1 | Public cloud | AWS only, plus on-prem |
| A2 | "A small share of clusters" | A release that shows its fault in the first two rings, or during their soak, reaches at most 15 clusters (5%). A fault that appears later is limited by the failure budget and the in-flight limit. Reworded in [#6](https://github.com/viallikavoo/fleet-rollout-controller/pull/6). |
| A3 | The 14 days | Calendar days, no change freeze |
| A4 | Upgrade time per cluster | Control plane and nodes in 6 hours or less |
| A5 | Spare capacity | Each site can drain the nodes of the clusters in flight (2 in a data center, 3 in a region) without losing service. Not verified; an open check in [ADR 0007](adr/0007-scenario.md). |
| A6 | Starting state | All clusters on a supported version, at most one minor behind |
| A7 | "Unreachable" | The management plane cannot see the cluster. Its workloads keep running. Outage length unknown. |
| A8 | Health signal | Each cluster reports version and health; treated as stale after a set time |
| A9 | Shared services | Git, registry and identity are reachable from every site, with a local cache on-prem |
| A10 | Infrastructure | None provisioned. The fleet is simulated. |
