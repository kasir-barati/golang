- Comments only when necessary.
- Be concise, short README, no emojis.
- No extra feature, focus on what has been asked.
- Do not add production API parameters, hooks, dependencies, abstractions, or behavior solely to make tests easier to write. Tests must adapt to the production design, not the reverse.
- Treat existing domain names, status values, event fields, and their JSDoc as authoritative. Do not repurpose a field or invent something without explicit approval. Ask if the intended semantics are unclear.
- Before reporting completion, run the relevant build and tests. If pre-existing or user-introduced tests fail, report the exact failure without modifying unrelated code.
- Do not expand an implementation step beyond the requested scope. Record deferred work in the plan instead of implementing it early.
- Before adding a file, dependency, service, Compose configuration, or deployment topology, first look for an existing approved pattern. If the required shape is not explicit, ask before introducing one.
- Before proposing a dependency, image or chart, check that it is maintained and not deprecated.
- Do not change Terraform-managed objects with kubectl; try changes through Terraform, or recreate the cluster afterwards.

Features are built one step at a time from `REQUIREMENTS.md`. Follow [PROCESS.md](docs/process/PROCESS.md) for each step.
