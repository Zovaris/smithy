### Details

- Regular expressions in the agent roles, roster, usage script and connect packages compile on first use (`internal/x/lazyre`), not at program start: `smithy --version` allocates 1.1 MB less at start (about 8.3 to 7.8 ms).
