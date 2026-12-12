### Details

- TK-225: the warm Go cache (saved on each push to main or release/*) holds only what pull requests read: the coverage build of the go job and the trimpath binary. The race and Windows/macOS builds that only a pull request into main uses are no longer cached; that pull request compiles them itself. Every check job restores a smaller cache, and the go job no longer compiles its coverage build cold.
