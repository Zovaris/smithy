package main

import (
	"bufio"
	"fmt"
	"os"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop/provider"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/codemode"
	_ "github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/chat"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/serveview"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
)

// registerHarness adds the daemon, chat, web, board and API commands (docs/adr/0009).
func registerHarness() {
	registerBoard()
	registerMcp()
	registerMemory()
	registerWorkflow()
	kit.Version, daemon.Version, stats.Version = version, version, version
	agents.APIProvider = provider.New
	agents.CodeMode = func(t apiloop.Tools) apiloop.Tools { return codemode.Wrap(t, codemode.Limits{}) }
	register("daemon", harnessSummary["daemon"], daemon.Usage, "--bg --port= --mode= --linger= --persist --idle-exit= --demo --agent= --once --max-hours=", func(args []string) int {
		return daemon.Main(args, serveview.RunServeView)
	})
	registerSub("daemon", "install", "--system --port= --dry-run")
	registerSub("daemon", "uninstall", "--system --dry-run")
	registerSub("daemon", "status", "")
	register("stop", harnessSummary["stop"], daemon.StopUsage, "", func([]string) int {
		return daemon.Stop(os.Stdout, 10*time.Second)
	})
	register("attach", harnessSummary["attach"], chat.AttachUsage, "--", chat.Attach)
	register("chat", harnessSummary["chat"], chat.ChatUsage, "--standalone --server= --session= --", chat.Chat)
	register("welcome", harnessSummary["welcome"], chat.WelcomeUsage, "--server= --", func(args []string) int {
		return chat.Chat(append([]string{"--welcome"}, args...))
	})
	register("web", harnessSummary["web"], daemon.WebUsage, "--", func(args []string) int {
		tok := func() (string, error) { return daemon.LoadToken(daemon.TokenFile(), false) }
		return daemon.Web(args, daemon.Running, tok, kit.OpenURL, os.Stdout, os.Stderr)
	})
	register("pair", harnessSummary["pair"], daemon.PairUsage, "--ro list revoke", func(args []string) int {
		return daemon.PairCmd(args, os.Stdout, os.Stderr)
	})
	register("push", harnessSummary["push"], daemon.PushUsage, "list revoke", func(args []string) int {
		return daemon.PushCmd(args, os.Stdout, os.Stderr)
	})
	register("storage", harnessSummary["storage"], daemon.StorageUsage, "clean worktrees rm merged --days= --json --yes --force", func(args []string) int {
		return daemon.StorageCmd(args, daemon.StorageEnv{TTY: terminal(os.Stdin)})
	})
	register("migrate", harnessSummary["migrate"], daemon.MigrateUsage, "from --harness= --dir= --to= --limit= --json", func(args []string) int {
		return daemon.MigrateCmd(args, daemon.MigrateEnv{In: os.Stdin, TTY: terminal(os.Stdin), Out: os.Stdout, Err: os.Stderr})
	})
	registerSub("storage", "clean", "--days= --yes")
	registerSub("storage", "worktrees", "--json --yes --force")
	register("servers", harnessSummary["servers"], remote.Usage, "list add rm use discover --code", func(args []string) int {
		return remote.Cmd(args, remote.Env{})
	})
	register("remote", harnessSummary["remote"], daemon.RemoteUsage, "on status off --yes --no-qr --tailscale --tailnet --auth-key-file --ephemeral --tag --control-url --name --ssh --cloudflare --public", func(args []string) int {
		return daemon.RemoteCmd(args, &daemon.RemoteEnv{})
	})
	register("join", harnessSummary["join"], remote.JoinUsage, "--", func(args []string) int {
		return remote.JoinCmd(args, joinEnv())
	})
	register("bridge", harnessSummary["bridge"], daemon.BridgeUsage, "--pair", func(args []string) int {
		return daemon.BridgeCmd(args, daemon.BridgeEnv{})
	})
	noArgs = func() int { return chat.Chat(nil) }
	serveMain = daemon.ServeOrAttach
}

// joinEnv asks for a missing pairing code on the terminal and opens the chat on the joined server.
func joinEnv() remote.Env {
	var e remote.Env
	if terminal(os.Stdin) {
		in := bufio.NewReader(os.Stdin)
		e.Ask = func(q string) (string, error) {
			fmt.Fprint(os.Stdout, q)
			return in.ReadString('\n')
		}
	}
	if terminal(os.Stdin) && terminal(os.Stdout) {
		e.Open = func(name string) int { return chat.Chat([]string{"--server", name}) }
	}
	return e
}
