### Details

- Scope Go, web and Windows launcher checks to changed files. Markdown skill
  edits still run the skill and CLI integration suite.
- Allow 30 minutes for cold desktop packaging and ship desktop installers for
  macOS Apple Silicon, Linux x64 and Windows x64. The Go CLI platform list is unchanged.
- After publishing the CLI, build its tagged desktop source with a Rust cache
  reused across releases on the default branch.
