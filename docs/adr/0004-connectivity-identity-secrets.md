# 0004: Connectivity, workload identity, secrets

Status: accepted, 2 Dec 2026

## Decision
- **Network:** two Direct Connect links per data center into a Transit Gateway. BGP. One non-overlapping IP plan, pod ranges included. Encryption on top, because the links are not encrypted by default. Gateways between clusters; no fleet-wide mesh.
- **Workload identity:** token federation. On-prem clusters publish their service-account token issuer and AWS IAM trusts it. EKS uses Pod Identity. Teams only see a service account.
- **Secrets:** External Secrets Operator with AWS Secrets Manager. Secrets are synced into each cluster.

## Network
| Option | R | S | V | Sec | D2 | Total |
|---|---|---|---|---|---|---|
| VPN over the internet only | 2 | 2 | 3 | 3 | 4 | 14 |
| **Direct Connect x2 + Transit Gateway + gateways** | 5 | 4 | 4 | 4 | 4 | 21 |
| The same + one mesh across the fleet | 3 | 2 | 4 | 4 | 2 | 15 |
| The same + a mesh inside a cell where needed | 4 | 4 | 4 | 5 | 3 | 20 |

A single Cilium ClusterMesh holds 255 clusters by default and is a shared failure domain. A mesh inside a cell stays possible.

## Workload identity
| Option | R | S | V | Sec | D2 | Total |
|---|---|---|---|---|---|---|
| Stored access keys | 3 | 3 | 2 | 1 | 2 | 11 |
| **Token federation** | 4 | 4 | 4 | 5 | 4 | 21 |
| SPIFFE/SPIRE | 4 | 4 | 4 | 5 | 2 | 19 |
| Certificates (IAM Roles Anywhere) | 4 | 3 | 3 | 4 | 3 | 17 |

## Secrets
| Option | R | S | V | Sec | D2 | Total |
|---|---|---|---|---|---|---|
| Encrypted secrets in Git | 5 | 3 | 2 | 3 | 3 | 16 |
| **External Secrets + AWS Secrets Manager** | 4 | 4 | 4 | 4 | 5 | 21 |
| External Secrets + self-hosted Vault | 4 | 3 | 4 | 5 | 2 | 18 |
| Mount directly from the store | 2 | 3 | 3 | 4 | 3 | 15 |

## Consequences
- Workloads keep running through a link outage: credentials and secrets already in the cluster stay valid until they expire; only refreshes wait.
- On-prem depends on AWS for identity and secret updates.

## Open checks
- IAM identity-provider limit per account against 120 on-prem clusters.
- VPN as backup for Direct Connect.
