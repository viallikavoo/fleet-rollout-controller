# 0001: Cluster lifecycle

Status: accepted, 2 Dec 2026

## Context
300 clusters: 120 on-prem on bare metal in 6 data centers, 180 on EKS in 3 regions. Create, upgrade (Kubernetes version, node image, add-ons) and decommission must work the same way on both sides.

## Decision
- **OpenTofu owns the foundation:** accounts, VPCs, Transit Gateway, Direct Connect, DNS, base IAM, KMS, registries, and the management clusters.
- **Cluster API owns the clusters:** EKS control planes and node groups, per-cluster security groups and identity provider, and on-prem machines.
- Rule: what outlives a cluster is OpenTofu; what is created and deleted with a cluster is Cluster API. Cluster API uses existing VPCs.
- **On-prem:** Metal3 provisions servers; Ubuntu with the kubeadm providers.
- **Immutable rules:** nodes are never patched in place. Every change is a new golden image. Nodes are replaced, not repaired. No SSH in normal operation. Drifted nodes are replaced.

## Lifecycle tooling
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| **OpenTofu foundation + Cluster API** | 4 | 4 | 4 | 4 | 4 | 20 / 25 |
| Terraform/OpenTofu only | 2 | 2 | 3 | 3 | 3 | 13 / 25 |
| Separate tools per side | 3 | 3 | 2 | 2 | 2 | 12 / 25 |

Cluster API reconciles continuously, works on every cluster in parallel and rolls nodes inside each cluster. Terraform acts only when run and takes one apply per state.

## Bare metal and node OS
| Option | Verdict |
|---|---|
| **Metal3 + Ubuntu + kubeadm providers** | The path Metal3 documents. No licence. One interface with EKS. |
| Metal3 + Flatcar | Immutable by design and free. Metal3 is not on Flatcar's supported list; Ignition support in the kubeadm provider is alpha. First pilot candidate. |
| Metal3 + Talos via its Cluster API providers | Community-maintained since Aug 2026. An open Metal3 provider bug breaks control-plane config. Second pilot candidate. |
| Talos + Omni | In-place upgrades with rollback. A second lifecycle tool and a commercial per-core licence. |
| SL Micro + RKE2 | Documented. Needs a subscription and a different Kubernetes distribution. |

With these providers a node upgrade reinstalls the server. Cluster API's in-place update hooks are alpha and need an update extension that nobody ships for the OS, so this holds for the other options too unless we write one.

## Node drains must always finish
A node upgrade drains the node first, and a drain can wait forever on a pod disruption budget. Three rules keep upgrades moving:
- **No blocking budgets.** The platform generates each service's disruption budget from its service file, always allowing at least one pod to move. A policy rejects any budget that allows none.
- **A time limit per node.**
  - On-prem: Cluster API's drain timeout and volume-detach timeout are both set (each waits forever by default). When they pass, Cluster API stops waiting and removes the machine; pods still on it stop with it.
  - EKS managed node groups: a blocked eviction fails the update after 15 minutes. The update is then retried as a forced update.
  - A critical rollout can use shorter limits.
- **A stuck cluster is visible.** A cluster that passes its progress deadline shows as overdue and raises an alert that names what is blocking it.

Removing a node that did not drain can briefly interrupt a service that ignored the rules. That is the stated trade for a fleet that can always be patched.

## Consequences
- An OS image pipeline to maintain.
- Node upgrades reinstall servers; they run in parallel across clusters.
- Immutability is policy, not built into the OS. The OS layer stays swappable.
- Management clusters are a dependency (see 0002).

## Open checks
- Pin the Cluster API version; ClusterClass maturity differs by release.
- Cluster API v1.16 stops serving the v1beta1 contract.
