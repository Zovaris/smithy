### New

- A plan lists the packages the build adds. Approve allows them, and the workers add them with `smithy deps add`; any other package needs a person.

### Fixed

- An issue in a new project no longer ends blocked because its first dependencies could not be installed.
- The retry on a stronger model, and an issue approved again, go on in the same branch and worktree. They used to be refused, and started an agent for nothing up to three times.
- A task that needs a person (a denied command, a missing tool or key) is not tried again on a stronger model.
