### Fixed

- A project with no tests at all, a page of plain HTML for example, is merged on what was shown; before, `ci.none` waited for tests that do not exist.
- Writing "merge" in an idea's thread merges it in auto mode too. When its tests did not pass or run, smithy says so first and merges once you write it again. A red check still stops it.
- "Do it", "publish it" and the like in an idea's thread merge what was shown in auto mode; in manual mode smithy asks for the plain "merge". It no longer answers that it can only plan.
- "Reading it. The answer or the changed plan comes here." is gone: the thread shows that smithy is writing instead (Discord and Telegram).
- An answer in an idea's thread is no longer cut at 500 characters.
