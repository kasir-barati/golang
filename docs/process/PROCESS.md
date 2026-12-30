# Process

`REQUIREMENTS.md` is split into steps. Work one step per pass through this loop.

1. Resolve any `pending` entry in `logs/` (see [SELF_IMPROVE.md](./SELF_IMPROVE.md)). Then find the next unimplemented step from `REQUIREMENTS.md`, the code and `git log`. Do not redo a finished step or start a later one.
2. Build only that step's scope.
3. Add tests for the step and run its "Verify" line. Run `task test` and `task lint:check` in `resilient-chat-service/`.
4. If reality differs from `REQUIREMENTS.md`, say so and propose the change.
5. Do the self-improvement pass in [SELF_IMPROVE.md](./SELF_IMPROVE.md).
6. Report what changed, how it was verified, what was not verified and any proposed process changes. Then stop and wait for code review.
7. Commit only after the review is approved and a commit is asked for, one commit per step, naming the step number.
