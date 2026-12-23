# Response reports relay

Standalone Go standard-library relay. The public endpoint is `POST /api/response-reports`, JSON object containing required `reason` (`unsafe`, `sexual`, `hate`, `privacy`, `misleading`, `other`) and optional string `excerpt` (up to 2000 Unicode code points). Unknown, duplicate and null fields are rejected, as are invalid UTF-8 and bodies over 16384 bytes. It returns `201 {"id":"<32 lowercase hex>"}` only after GitHub returns 201. Errors reveal no upstream details. OPTIONS supports public cross-origin requests without credentials; no public read endpoint exists. Do not send identifiers or credentials. The relay does not forward the client IP or log requests or their contents. It does not store reports locally.

The random ID is a receipt, not a way to retrieve a report. A timeout or lost response after GitHub creates an issue may result in an issue without a receipt; retries can create duplicates. The GitHub private-repository check precedes every submission and fails closed, but repository visibility must also be administratively protected against concurrent changes. GitHub stores report data and its own operational metadata under its policies. This is not an anonymous channel against GitHub or the proxy operator. Do not submit sensitive personal information.

## GitHub setup and moderation

Create a dedicated **private** repository, restrict membership, disable GitHub Actions entirely in repository settings, disable unnecessary integrations, webhooks and notifications, and protect visibility and access settings. Create a fine-grained token restricted to that repository, with Issues read/write and metadata read access only. Store it in a server-side file readable only by the service account (mode 0600), never in source control, configuration arguments, logs or the browser. Rotate and revoke it when required. The relay checks `private: true` using GitHub's repository API before each issue; it never follows redirects. Repository settings, GitHub service availability and token permissions remain the operator's responsibility.

Issues have a receipt in the title. The body contains the reason and the excerpt encoded as UTF-8 hex, preventing user text from becoming Markdown, mentions, links or commands. Moderators must decode hex in a safe viewer that escapes control characters, not directly into a terminal. Review each report, assess the response against policy, take the appropriate product or safety action using the relevant internal process, then close and **delete** the issue (closing alone does not remove its data). Review at least daily and manually delete all issues within 30 days of creation, including closed issues. This is an operational policy, not automatic retention; verify GitHub's deletion and backup policies separately. Restrict moderators and audit access.

Run this command from `reports/` with an authorized moderator account on a private screen. Replace the repository and issue number. The viewer prints a quoted string and escapes control characters. Do not copy the report into an online decoder or paste the body into a shell command.

```sh
gh issue view 42 --repo OWNER/PRIVATE_REPO --json body --jq .body | python3 view.py
```

## Build and run

From this directory, with Go 1.22 or later:

```sh
export TMPDIR="$(cd .. && pwd)/build/reports-tmp" GOTMPDIR="$(cd .. && pwd)/build/reports-tmp"
mkdir -p "$TMPDIR"
go test ./...
go build -o response-reports .
./response-reports -listen 127.0.0.1:8098 -repo OWNER/PRIVATE_REPO -token-file /etc/response-reports/token
```

Example systemd unit (install binary and token separately; replace paths and repository):

```ini
[Unit]
Description=Response reports relay
After=network-online.target
[Service]
User=response-reports
Group=response-reports
ExecStart=/usr/local/bin/response-reports -listen 127.0.0.1:8098 -repo OWNER/PRIVATE_REPO -token-file /etc/response-reports/token
Restart=on-failure
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
[Install]
WantedBy=multi-user.target
```

Example nginx configuration. Put the zone in `http {}` and location in the TLS `server {}` for coddy.dev. Keep the existing TLS configuration. Ensure no other proxy, WAF or application layer logs request bodies, query strings, IPs or headers for this endpoint. Do not enable nginx debug logging here. This location disables access logging; nginx error logs may still contain client IPs, so use a separate restricted error log and apply your operational retention policy. Nginx has no request-body logging by default; do not add one. The rate limiter necessarily keeps transient client IP state in nginx memory, not in this service or GitHub. Adjust for legitimate traffic.

```nginx
# http context
limit_req_zone $binary_remote_addr zone=response_reports:10m rate=2r/m;
# server context
location = /api/response-reports {
    access_log off;
    error_log /var/log/nginx/response-reports-error.log crit;
    client_max_body_size 16k;
    client_body_buffer_size 16k;
    client_body_timeout 10s;
    limit_req zone=response_reports burst=4 nodelay;
    limit_req_status 429;
    proxy_connect_timeout 3s;
    proxy_send_timeout 15s;
    proxy_read_timeout 15s;
    proxy_set_header Host 127.0.0.1;
    proxy_set_header X-Forwarded-For "";
    proxy_set_header X-Real-IP "";
    proxy_set_header Cookie "";
    proxy_pass http://127.0.0.1:8098;
}
```

The in-process limit is eight concurrent submissions, not a per-client rate limiter. The nginx limit is essential; consider additional upstream abuse protection that preserves privacy. The relay has bounded request sizes and HTTP timeouts, but GitHub quotas and targeted abuse can still deny service. Do not expose the loopback listener externally. No real GitHub calls are made by the tests.
