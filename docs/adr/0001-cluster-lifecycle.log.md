# 0001 decision log

How ADR 0001 was reached: the owner's questions, the answers, the research, and what changed. Wording is cleaned up; content is unchanged.

| # | Owner asked or decided | Answer and research | Effect on the decision |
|---|---|---|---|
| 1 | Which tool should create, upgrade and delete the 300 clusters? | Options: Cluster API, Terraform/OpenTofu, separate tools per side. Recommended Cluster API. | Starting point. |
| 2 | Which is better, Cluster API or Terraform, for scaling, reliability, parallelism and speed? | Cluster API: reconciles continuously, every cluster in parallel, rolling node upgrades built in. Terraform: acts only when run, one apply per state, fleet parallelism must be built in CI; better for previews and non-cluster resources. Evidence: Mercedes-Benz started on Terraform with 200 clusters and runs close to 1,000 on Cluster API. | Cluster API confirmed for clusters. |
| 3 | Is Cluster API an operator model? | Yes: custom resources plus controllers in a management cluster, with pluggable providers. | None. |
| 4 | Does everything below the cluster (VPC, IAM, other AWS resources) stay in Terraform? | Yes. What outlives a cluster belongs in OpenTofu; what is created and deleted with a cluster belongs in Cluster API. | **Changed:** from "Cluster API or Terraform" to "OpenTofu for the foundation, Cluster API for the clusters". |
| 5 | Was that the original suggestion? | Partly. Cluster API was; the either/or framing was wrong and the split was missing. | Framing corrected. |
| 6 | How are bare metal servers installed and upgraded? | Options: Metal3, Talos with Omni, Tinkerbell. Recommended Metal3. | Starting point. |
| 7 | Should Talos Linux be considered as the node OS? | Talos and Metal3 do different jobs and could be combined through Talos's Cluster API providers. Recommendation moved to that combination, marked unverified. | Recommendation changed, pending verification. |
| 8 | Verify which option fits best. | Research 1: the vendor marked the Talos Cluster API providers "no longer actively developing" (Aug 2026); no documentation for Talos on Metal3; Omni is a separate tool under a commercial licence with no Cluster API integration; Talos upgrades in place with rollback. | **Changed:** recommendation moved to Talos with Omni on-prem, Cluster API for EKS. |
| 9 | Keep on-prem and cloud as alike as possible, with room to change later. Does this affect the cloud side? | The cloud side is unchanged in every option. Least divergence is Cluster API + Metal3 + a standard Linux: one interface for all 300 clusters; the OS stays swappable. | **Changed:** recommendation moved to Metal3 with a standard Linux. |
| 10 | Why would Talos be on the table, and can it be used as the OS in this option? | Talos is immutable, API-driven and upgrades by image swap. Under Cluster API it needs its own providers, so it is not a drop-in for kubeadm. | None. |
| 11 | What does Omni cost? | Published list prices are per core per year for the tiers that apply; self-hosted pricing is not published; no free production tier. | Supports the choice against Omni. |
| 12 | **Decided:** Metal3 with a standard Linux, for cost and one interface on-prem and in the cloud. | | Decision 2 recorded. |
| 13 | Why is this OS "mutable"? | A standard Linux can be changed after install (packages, SSH, writable system files). Mitigation: treat nodes as immutable by rule. | Immutable rules added. |
| 14 | Why not Talos instead of Ubuntu? Are there alternatives? Search more. | Research 2 (immutable OS options on Metal3): none is free, single-tool and documented. Flatcar is closest (free, same providers; not on its supported list for Metal3; Ignition support alpha). SL Micro + RKE2 needs a subscription. Kairos immature. Bottlerocket bare metal unsupported. Research 3 (Talos, deeper): the providers are still developed by community contributors and released by the vendor in maintenance mode; an open Metal3 provider bug breaks Talos control-plane config; upgrades are replace-only; stable releases use the older Cluster API contract. No OS gets in-place upgrades through Cluster API today. | **Corrected:** "Talos providers are abandoned" was wrong; the real weaknesses are the unproven Metal3 pairing and replace-only upgrades. Ubuntu stays; Flatcar and Talos recorded as pilot candidates. |
| 15 | **Decided:** Ubuntu with immutable rules. Was Metal3 the best choice? | Yes on the evidence: CNCF incubating, the Cluster API provider for bare metal, adopters include Ericsson, Deutsche Telekom, IKEA and Adyen. Tinkerbell was checked only briefly; MAAS not evaluated. | Final. |
| 16 | Agent review of the ADR | Nit: "no in-place OS upgrade with any OS" was too broad, since Cluster API has alpha in-place hooks. | Claim qualified. |

## Sources
- Mercedes-Benz case study: https://www.cncf.io/case-studies/mercedes-benz/
- Cluster API AWS provider, EKS: https://cluster-api-aws.sigs.k8s.io/topics/eks/
- Metal3: https://book.metal3.io/introduction · adopters: https://github.com/metal3-io/community
- Talos Cluster API providers: https://github.com/siderolabs/cluster-api-bootstrap-provider-talos · https://github.com/siderolabs/cluster-api-control-plane-provider-talos
- Vendor note on community maintenance: https://siderolabs.com/blog/talos-linux-capi-community-maintenance/
- Metal3 provider issue with Talos: https://github.com/metal3-io/cluster-api-provider-metal3/issues/3437
- Omni licence and pricing: https://docs.siderolabs.com/omni/self-hosted/production-vs-non-production · https://www.siderolabs.com/pricing
- Flatcar: https://www.flatcar.org/docs/latest/ · Ignition in Cluster API: https://cluster-api.sigs.k8s.io/tasks/experimental-features/ignition
- SUSE Edge with Metal3: https://documentation.suse.com/suse-edge/3.5/html/edge/quickstart-metal3.html
- Cluster API in-place updates: https://www.kubernetes.io/blog/2026/01/27/cluster-api-v1-12-release/
