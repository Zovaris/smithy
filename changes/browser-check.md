### Fixed

- An unattended worker can run the check it wrote in `.smelt/` (`node .smelt/check.mjs`), so it can look at its page in a browser; before, the issue ended up blocked and Try again blocked it once more. A check that can't run no longer stops the work: the pull request says what was not checked.
- The message of a blocked issue starts with a plain sentence: what is missing and what you can do.
