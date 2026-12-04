package api

import "context"

// Services is GET /v1/services: what the daemon runs and which switches are on.
type Services struct {
	Daemon    ServiceDaemon    `json:"daemon"`
	Auto      ServiceAuto      `json:"auto"`
	Tend      ServiceTend      `json:"tend"`
	Tailscale ServiceTailscale `json:"tailscale"`
	Webhooks  ServiceWebhooks  `json:"webhooks"`
}

// ServiceDaemon is the running daemon; zero when it is stopped.
type ServiceDaemon struct {
	PID  int `json:"pid"`
	Port int `json:"port"`
}

// ServiceAuto is auto mode: the auto.enabled switch, its limits and the orchestrators running.
type ServiceAuto struct {
	Enabled   bool     `json:"enabled"`
	Sources   []string `json:"sources"`
	MaxPerDay int      `json:"max_per_day"`
	Hours     string   `json:"hours"`
	Running   int      `json:"running"`
}

// ServiceTend is the daemon tender: tend.daemon and the PRs it follows.
type ServiceTend struct {
	Mode string `json:"mode"`
	PRs  int    `json:"prs"`
}

// ServiceTailscale says whether tailscale serve proxies to the daemon.
type ServiceTailscale struct {
	Serving bool   `json:"serving"`
	URL     string `json:"url"`
}

// ServiceWebhooks says which webhook secrets are set.
type ServiceWebhooks struct {
	GitHub bool `json:"github"`
	Linear bool `json:"linear"`
}

// Services is GET /v1/services.
func (c *Client) Services(ctx context.Context) (Services, error) {
	var s Services
	err := c.call(ctx, "GET", "/v1/services", nil, &s)
	return s, err
}

// SetAuto is PUT /v1/auto: turn auto mode on or off.
func (c *Client) SetAuto(ctx context.Context, enabled bool) (ServiceAuto, error) {
	var a ServiceAuto
	err := c.call(ctx, "PUT", "/v1/auto", map[string]bool{"enabled": enabled}, &a)
	return a, err
}

// SetTend is PUT /v1/tend: set tend.daemon to off, watch or fix.
func (c *Client) SetTend(ctx context.Context, mode string) (ServiceTend, error) {
	var t ServiceTend
	err := c.call(ctx, "PUT", "/v1/tend", map[string]string{"mode": mode}, &t)
	return t, err
}
