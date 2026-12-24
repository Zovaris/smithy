### New

- The Skills page shows smithy's skills, yours and your projects', what each does and how often it was used. A switch leaves one out of the sessions smithy starts, without touching its file.

### Details

- `kit.skills_off` holds the names. Claude Code takes them as `skillOverrides`, Codex in its private config and OpenCode in its permissions; a skill that only other agents load shows no switch. API: `GET /v1/skills`, `GET` and `PUT /v1/skills/{name}`.
