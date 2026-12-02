# 0004 decision log

How ADR 0004 was reached: the owner's questions, the answers, the research, and what changed. Wording is cleaned up; content is unchanged.

| # | Owner asked or decided | Answer and research | Effect on the decision |
|---|---|---|---|
| 1 | Give the options for network, workload identity and secrets, scored against the focus areas and checked against good practice. | Network: VPN only; Direct Connect x2 with Transit Gateway and gateways; the same plus a fleet-wide mesh; the same plus a mesh per cell. Identity: stored keys; token federation; SPIFFE/SPIRE; certificates. Secrets: encrypted in Git; External Secrets with AWS Secrets Manager; External Secrets with Vault; direct mount. Research: Direct Connect resiliency models and Transit Gateway attachment; a single Cilium ClusterMesh holds 255 clusters by default (511 with a trade-off) and needs unique pod ranges; self-hosted clusters can federate with AWS IAM through a published token issuer and the pod identity webhook; EKS Pod Identity is EKS-only; Global Accelerator cannot target on-prem endpoints. | Options and scores recorded. |
| 2 | **Decided:** the recommended option in all three, after reviewing the others. | | Decision recorded. |
| 3 | Agent review of the ADR | "Workloads keep running through a link outage" was too strong: federated AWS credentials are short-lived, so on-prem calls to AWS fail once they expire, and restarted pods cannot get new ones. | **Changed:** consequences rewritten; services on the critical path must not depend on AWS calls or must state their tolerance. |

## Sources
- Direct Connect resiliency: https://docs.aws.amazon.com/directconnect/latest/UserGuide/resiliency_toolkit.html
- MACsec on Direct Connect: https://docs.aws.amazon.com/directconnect/latest/UserGuide/MACsec.html
- Cilium ClusterMesh limits: https://docs.cilium.io/en/stable/network/clustermesh/setup/index.html
- Self-hosted pod identity webhook: https://github.com/aws/amazon-eks-pod-identity-webhook/blob/master/SELF_HOSTED_SETUP.md
- EKS Pod Identity: https://docs.aws.amazon.com/eks/latest/userguide/pod-identities.html
- IAM Roles Anywhere: https://docs.aws.amazon.com/rolesanywhere/latest/userguide/introduction.html
- SPIFFE OIDC federation with AWS: https://spiffe.io/docs/latest/keyless/oidc-federation-aws/
- External Secrets Operator: https://external-secrets.io/latest/
- Global Accelerator endpoints: https://docs.aws.amazon.com/global-accelerator/latest/dg/introduction-how-it-works.html
