# Security

Report a vulnerability privately through
[GitHub's security advisories](https://github.com/Zovaris/smithy/security/advisories/new), not in a
public issue. Include what you found, how to reproduce it and the smithy version (`smithy version`).
You will get an answer within a week.

Supported: the latest release only. Updates: `smithy update`.

Every release asset is listed in `checksums.txt` and has a build attestation; `install.sh`
checks both before installing:

```bash
gh attestation verify smithy-darwin-arm64.tar.gz -R Zovaris/smithy
```
