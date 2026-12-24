### Fixed

- A project with no tests at all, a page of plain HTML for example, is merged on what was shown; before, `ci.none` waited for tests that do not exist.
- Writing "merge" in an idea's thread merges it in auto mode too. When its tests did not pass or run, smithy says so first and merges once you write it again. A red check still stops it.
