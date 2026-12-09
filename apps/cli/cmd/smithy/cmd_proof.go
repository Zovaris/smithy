package main

import "github.com/Zovaris/smithy/apps/cli/internal/work/proof"

func registerProof() {
	register("receipt", "run a command and record it as evidence for a claim", proof.ReceiptUsage,
		"--claim= --md --all --", proof.ReceiptMain)
	register("scan", "check a change's added lines and files for secrets", proof.ScanUsage, "--base=", proof.ScanMain)
}
