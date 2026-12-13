### Details

- The go job compiles its test binaries with `-gcflags=all=-dwarf=false` (a CI experiment, TK-231): no DWARF debug info in the test build, so the Go build cache is smaller. Tests and the release build are unchanged.
