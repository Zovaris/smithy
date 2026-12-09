package connect

import (
	"context"
	"net/url"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
)

type wsConn = wsframe.Conn

var errWSClosed = wsframe.ErrClosed

func wsDial(ctx context.Context, u *url.URL) (*wsConn, error) { return wsframe.Dial(ctx, u, nil) }

func wsURLOK(u *url.URL) bool {
	return u.Scheme == "wss" && (u.Hostname() == "slack.com" || strings.HasSuffix(u.Hostname(), ".slack.com"))
}
