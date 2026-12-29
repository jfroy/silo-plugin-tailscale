# Tailscale for Silo

Access Silo over HTTPS through your Tailscale network. No separate Tailscale daemon or port forwarding required.

## Setup

Requires a Silo server with network-access plugin support, with MagicDNS and HTTPS certificates enabled in Tailscale.

1. Download `plugin-<os>-<arch>` from [this fork’s releases](https://github.com/jfroy/silo-plugin-tailscale/releases/latest), [verify its signature](docs/DEVELOPMENT.md#releases), and upload the executable under **Plugins → Catalog → Install from a file**. To preserve your Tailscale node identity, upload over the existing plugin without uninstalling it. The community catalog installs the upstream build.
2. Enable the plugin, choose a hostname, and optionally enter a Tailscale auth key.
3. Save, then select **Connect** in **Settings > Network Access**. Sign in if prompted.
4. Open the reported HTTPS URL from a device running Tailscale. Silo apps with server discovery find a server whose hostname is `silo` on their own; for another hostname, type just that name. Check the hostname in the reported URL: if an older `silo` machine is still in your tailnet (for example after a reinstall), the new node is named `silo-1`, and apps probing `silo` reach the old one. Remove the stale machine in the Tailscale admin console. Turn **Discovery** off to keep port 80 closed.

## Direct connections behind NAT

Leave **WireGuard UDP port** blank or set it to `0` for automatic selection.
If you need a static port forward, choose an unused UDP port on the API host
and each proxy. The same setting applies to all hosts. After restarting the
plugin, verify the bound port because Tailscale can fall back to another port.
Forward only that UDP port through the router and any container networking,
keeping the same port number at each hop. Leave Silo's HTTP and HTTPS ports private.

## Sign in with Tailscale

People whose device reaches Silo over Tailscale can sign in as the device's owner, with no password: a TV signed in to Tailscale gets a "Continue as" button. Turn it on under **Settings > Sign-in > Network sign-in** in Silo (Silo with network identity sign-in support is required).

- **Who can sign in.** By default, anyone whose untagged device reaches the Silo node, including people you share the node with. Set **Who can sign in** to *Only people granted siloserver.org/cap/silo* to require a grant. Tagged devices never sign in this way.
- **Roles.** A grant in your tailnet policy sets the Silo role:

  ```hujson
  "grants": [
    {"src": ["group:family-admins"], "dst": ["tag:silo"],
     "app": {"siloserver.org/cap/silo": [{"role": "admin"}]}},
    {"src": ["autogroup:member", "autogroup:shared"], "dst": ["tag:silo"],
     "app": {"siloserver.org/cap/silo": [{"role": "user"}]}}
  ]
  ```

  `{"role":"admin"}` makes someone a Silo admin; `{"role":"user"}` (or `{}`) a regular user. Any other value, such as `{"role":"Admin"}` or a misspelled key, grants nothing. A person's role is the highest any of their devices is granted, because a Silo account has one role: a grant that depends on the device (posture or source) decides which devices can sign in, not which role a device gets. Without a grant the role is left to Silo, so removing someone's admin grant does not demote them: grant `{"role":"user"}` instead. Anyone who can edit the tailnet policy can make themselves a Silo admin. When an account also signs in through Silo's main sign-in provider (OIDC or LDAP), that provider sets its role instead.
- **Removal.** Someone removed from the tailnet, or whose share is revoked, can no longer reach Silo, and Silo signs their sessions out at its next access re-check.
- **Shared devices.** Everyone using a device signs in as whoever signed that device in to Tailscale, with that person's role, and can link that person's identity to their own Silo account. Sign shared TVs in to Tailscale as someone without an admin grant; Silo profiles keep the household's watching apart.
- **Relays.** A device that forwards other people's traffic to Silo under its own Tailscale address (a reverse proxy, Tailscale Serve or Funnel on another machine, a NAT or Docker host) would make everyone behind it look like its owner. Requests that carry forwarding headers (`X-Forwarded-For`, `Forwarded`, `Via`, Tailscale Serve's headers) get no "Continue as" button. A plain TCP forwarder or NAT shows none: tag every device that relays traffic to Silo.
- **Subnet routers.** A subnet router signs in as its owner like any other device. Machines on the LAN behind it reach Silo with their own LAN addresses, which Tailscale matches to no one, so they get no "Continue as". If one of your routers rewrites forwarded LAN traffic to its own Tailscale address, set **Subnet routers** to **Cannot sign in**. Exit nodes are not affected.

Funnel (public internet access) was removed: Silo is reachable only from your tailnet. An install that had it on stops answering publicly at the first start of this version.

[Developer documentation](docs/DEVELOPMENT.md)

## Community maintenance

This fork adds Tracearr integration. The upstream community plugin is maintained in the
[`Silo-Community`](https://github.com/Silo-Community) organization by
[ironicbadger](https://github.com/ironicbadger). Use
[GitHub Issues](https://github.com/Silo-Community/silo-plugin-tailscale/issues)
for support and bug reports. Security reports should follow
[`SECURITY.md`](SECURITY.md).

Licensed under the [MIT License](LICENSE).

### Optional private GeoIP resolver

Mount a dedicated CA bundle (ca.crt) and server certificate and key (tls.crt and tls.key) at /etc/silo-peer-geo to enable a TLS 1.3 listener on TCP 9444. Leave the directory absent to disable it. Restrict this port to the monitoring network. Anyone with a trusted client certificate bearing the exact DNS SAN tracearr-peer-geo can query active peers. Restrict issuance accordingly.

GET /v1/peer takes a single overlay IP in X-Overlay-IP. A 200 response carries the direct IP without its port in X-Direct-IP. A 204 means no usable path, including relay and inactive peers. Status failures return 503. Never log these headers or use the result for authentication. Query the node that serves playback. The resolver does not aggregate proxy nodes.

For live display only, send X-Peer-Details set to 1. Read X-Peer-Path (direct, derp or peer-relay) even on 204 responses. X-Client-IP can include a private LAN address on a direct path. X-DERP-Region carries a region code when available. Missing path means unknown. Keep these headers out of logs and persistent storage.
