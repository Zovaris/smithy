package daemon

// RaiseFileLimit does nothing on Windows, which has no open-file soft limit to raise.
func RaiseFileLimit() uint64 { return 0 }
