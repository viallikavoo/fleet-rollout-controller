# 0004: Connectivity, workload identity, secrets

Status: accepted, 2 Dec 2026

## Decision
- **Network:** two Direct Connect links per data center into a Transit Gateway. BGP. One non-overlapping IP plan, pod ranges included. Encryption on top, because the links are not encrypted by default. Gateways between clusters; no fleet-wide mesh.
- **Workload identity:** token federation. On-prem clusters publish their service-account token issuer and AWS IAM trusts it. EKS uses Pod Identity. Teams only see a service account.
- **Secrets:** External Secrets Operator with AWS Secrets Manager. Secrets are synced into each cluster.

## Network
![Network between on-prem and AWS](img/0004-network.png)

Address ranges in the diagram are examples.

*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| VPN over the internet only | 2 | 2 | 3 | 3 | 4 | 14 / 25 |
| **Direct Connect x2 + Transit Gateway + gateways** | 5 | 4 | 4 | 4 | 4 | 21 / 25 |
| The same + one mesh across the fleet | 3 | 2 | 4 | 4 | 2 | 15 / 25 |
| The same + a mesh inside a cell where needed | 4 | 4 | 4 | 5 | 3 | 20 / 25 |

A single Cilium ClusterMesh holds 255 clusters by default and is a shared failure domain. A mesh inside a cell stays possible.

## Workload identity
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| Stored access keys | 3 | 3 | 2 | 1 | 2 | 11 / 25 |
| **Token federation** | 4 | 4 | 4 | 5 | 4 | 21 / 25 |
| SPIFFE/SPIRE | 4 | 4 | 4 | 5 | 2 | 19 / 25 |
| Certificates (IAM Roles Anywhere) | 4 | 3 | 3 | 4 | 3 | 17 / 25 |

## Secrets
*Scored 1 to 5, higher is better. Total out of 25.*

| Option | Resiliency | Mgmt-plane scale | Visibility | Security | Day-2 | Total |
|---|---|---|---|---|---|---|
| Encrypted secrets in Git | 5 | 3 | 2 | 3 | 3 | 16 / 25 |
| **External Secrets + AWS Secrets Manager** | 4 | 4 | 4 | 4 | 5 | 21 / 25 |
| External Secrets + self-hosted Vault | 4 | 3 | 4 | 5 | 2 | 18 / 25 |
| Mount directly from the store | 2 | 3 | 3 | 4 | 3 | 15 / 25 |

## Consequences
During a link outage between a data center and AWS (length unknown, assumption A7):
- Secrets already synced into a cluster stay available. Updates wait.
- AWS credentials from token federation are short-lived. Once they expire, calls from on-prem pods to AWS fail until the link returns. Restarted pods cannot get new ones.
- So on-prem workloads keep running only as far as they do not need AWS APIs. Services on the critical path must not depend on AWS calls, or must state how long they tolerate the outage.
- On-prem depends on AWS for identity and secret updates.

## Open checks
- IAM identity-provider limit per account against 120 on-prem clusters.
- VPN as backup for Direct Connect.
