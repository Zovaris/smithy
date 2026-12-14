### Highlights

- See which commits are signed: `smithy commit signatures [<range>]` lists each commit as signed,
  unsigned, bad or unknown with a summary line; `--require` exits 1 unless every one is validly
  signed, so it can gate a script. `/commits` in the TUI and the web marks signed (✓), bad (✗)
  and uncheckable (?) commits.
- Opt-in check on pull: `git.verify_signatures` (`off`, `warn`, `require`; default `off`). When
  `smithy cleanup` fast-forwards the local base branch to origin, `warn` names the new commits that
  are not validly signed, and `require` names them and leaves the branch where it was.

### Details

- Signature states come from git's own check (`%G?`), so they follow your `gpg.format`,
  `gpg.ssh.allowedSignersFile` and keyring. A good signature from an untrusted key counts as signed;
  expired, revoked and uncheckable signatures are unknown.
- Smithy installs no git hooks for this.
