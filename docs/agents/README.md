# Agent session stores

The scanner reads [`engine/internal/agentdocs/agents.yaml`](../../engine/internal/agentdocs/agents.yaml).
This copy is the same file. A test fails when the two differ.

Each entry says, for one agent:

- `format` — the file shape the reader expects
- `native_id` — the identifier the agent itself assigned; AgentFerry does not invent a replacement when that id is present
- `attribution` — how a session is tied to a project folder. No evidence means the session stays unattributed
- `vars` — environment variables the agent uses to move its store. These must match `storeSpecs` in `engine/internal/sessions/stores.go`
- `non_session` — names in that folder that are not conversations
- `inferred` — folders used only when the agent's own configuration and the platform default are absent. A hit is labeled inferred, confidence 40

Confidence of a resolved folder: manual 100, the agent's own variable 90, another account 80, the platform default 70, an extra folder 60, inferred 40.

The original file on disk is the raw record. The parsed session is rebuildable from it. A field the transcript reader does not know is kept on the part instead of being dropped.
