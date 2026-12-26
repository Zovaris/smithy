### New

- The Docker image has Bun, and `NPM_TOOLS` and `APT_TOOLS` add what your projects need to build and test. Agents cannot install Debian packages, so an issue in a repo with another stack used to end up blocked.
