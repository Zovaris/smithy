### New

- One setting lets every agent run without permission checks, whatever the harness: `agent.permissions` set to `bypass`. The Docker image starts with it, so a worker no longer stops because a command was not on a list. On your own computer nothing changes unless you set it.

### Fixed

- OpenCode 2 ignored the rules smithy gives unattended and read-only runs, so it could run any command and read secret files. It gets them now in the form it reads.
- The OpenCode login and sessions are kept when the Docker container is re-created.

### Details

- `bypass` covers chats, unattended runs, agents over ACP and `api:` agents. Read-only runs, `auto.sandbox native` and the dangerous-command guard work as before. The setting is read from the user settings only, never from a repo. `SMITHY_AGENT_PERMISSIONS` changes its default.
- In a container an agent can then use every login it finds: docs/docker.md says which narrow keys to give it.
