# Self-improvement

Do this before reporting a step.

1. Look back at the step: bugs, failed checks, wrong assumptions and review feedback.
2. If something is worth improving, log it in `logs/step-<N>.md` (next to this file, gitignored): date, what happened, why, the proposed change and `Status: pending`. No finding, no file.
3. Prefer an enforced check (lint rule, test, hook) over a written instruction.
4. Do not edit `AGENTS.md`, `PROCESS.md`, this file or `.claude/` on your own. Show the proposed change and apply it only after approval.
5. Before the next step, every entry must be either `incorporated` (name the file changed) or `rejected` (give the reason).
