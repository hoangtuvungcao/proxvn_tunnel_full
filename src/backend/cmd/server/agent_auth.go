package main

import (
	"fmt"
	"net/http"
)

// serveAgentAuth tells AI agents how people sign in to ProxVN and use a tunnel
// key. It is public: it says nothing about how the server works inside.
func (st *staticSite) serveAgentAuth(w http.ResponseWriter, r *http.Request) {
	body := fmt.Sprintf(`# auth.md — ProxVN agent authentication

For agents reading ProxVN documentation or opening local development tunnels on behalf of their owner.

## Public access

No registration, API key, or bearer token is required for these read-only resources:

- [Documentation](https://%[1]s/docs/) and [Markdown index](https://%[1]s/llms.txt).
- [Documentation search](https://%[1]s/.well-known/search?q=ssh), using GET and the q query parameter.
- [Public API specification](https://%[1]s/openapi.json), GET /health, and GET /api/public/stats, /api/public/site, /api/public/connection.
- The public documentation MCP endpoint at https://%[1]s/mcp (Streamable HTTP). Discover it through the [server card](https://%[1]s/mcp/server-card). Its tools search documentation and return public links; they do not create or manage tunnels.

Send no credentials to public endpoints. Rate and concurrency limits still apply.

## Local tunnels and owner-provisioned API keys

Supported methods are anonymous tunnels (where allowed by operator policy) and an API key provisioned by the account owner for the native CLI or SSH gateway.

1. The owner registers or signs in at https://%[1]s/console/. Registration may be disabled; CAPTCHA, email verification and two-factor authentication may apply.
2. The owner obtains their tunnel API key in this deployment's Console and supplies it securely to the local ProxVN client. The key belongs to this deployment.
3. Run `+"`proxvn login <api-key>`"+` locally, then bind the connection to this deployment: `+"`proxvn http 3000 --discovery-url https://%[1]s/api/public/connection --insecure=false`"+`. Login only saves the key; it does not select or verify a server. Consult the [client guide](https://%[1]s/docs/client) and [SSH guide](https://%[1]s/docs/ssh) for gateway %[2]s.

Do not ask the owner for their password or two-factor code, and do not try to get around these steps.

The local `+"`proxvn mcp`"+` stdio server can open and manage anonymous tunnels. It currently does not forward the API key saved by `+"`proxvn login`"+`; use the regular CLI for account-linked tunnels and reserved names. Anonymous tunnel availability and limits depend on server policy.

## Credential use and rotation

A tunnel API key is only for opening tunnels. Do not send it to the documentation, search or MCP addresses, and keep it out of URLs, logs, shared files and source control.

The owner can replace the key in the Console at any time. The old key then opens no new tunnels; stop running tunnels separately when needed. `+"`proxvn logout`"+` removes the key saved on the computer and does not revoke it.

See the [account guide](https://%[1]s/docs/account) for creating and managing an account.
`, st.s.siteDomain(), st.s.tunnelHost())
	serveGenerated(w, r, "text/markdown; charset=utf-8", "public, max-age=300", body)
}
