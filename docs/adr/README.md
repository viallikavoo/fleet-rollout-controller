# Architecture decisions

| ADR | Decision |
|---|---|
| [0001](0001-cluster-lifecycle.md) | OpenTofu for the foundation, Cluster API for all clusters; Metal3 and Ubuntu on-prem with immutable rules |
| [0002](0002-management-plane.md) | Nine management cells, one per data center and AWS region |
| [0003](0003-delivery-rollout-drift.md) | Argo CD per cell; own rollout controller; Git and versioned bundles; labels and profiles; drift auto-corrected |
| [0004](0004-connectivity-identity-secrets.md) | Direct Connect and gateways; token federation; External Secrets with AWS Secrets Manager |

Options are scored 1 to 5 against the five focus areas: resiliency and blast radius (R), scalability of the management plane (S), observability and fleet-wide visibility (V), security and consistency (Sec), operability and day-2 (D2). Scores are judgement, not measurement.
