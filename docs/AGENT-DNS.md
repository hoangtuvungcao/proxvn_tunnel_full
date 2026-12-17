# Agent discovery DNS and DNSSEC

The agent-readiness audit reports discovery HTTPS answers without DNSSEC validation. DNSSEC needs a signed authoritative zone **and** a DS delegation in the parent zone; an application response cannot supply either one.

Public lookups on 2026-12-08 confirmed that `proxvn.io.vn` had no DNSKEY answer, no DS answer, and discovery answers with `AD=false`. The parent `io.vn` does have an authenticated DS chain. The `_index._agents`, `_a2a._agents`, and `_mcp._agents` HTTPS answers in the audit use `1 . alpn=h3,h2 ...`, consistent with Cloudflare's automatically generated wildcard HTTPS records. They do not establish that those agent services were deliberately configured.

## Publish actual discovery bindings

Deploy the HTTP catalog first. In Cloudflare **DNS > Records**, add this explicit ServiceMode record, with a 300 second TTL:

```dns
_index._agents.proxvn.io.vn. 300 IN SVCB 1 proxvn.io.vn. alpn="h2,http/1.1" port=443 mandatory=alpn,port
```

The Cloudflare **Name** field is `_index._agents`; priority is `1`, target is `proxvn.io.vn`, and the remaining text is the SvcParams value. SVCB records are DNS records without HTTP proxying; the target website can keep its existing Cloudflare proxy. No origin IP needs to appear in this record. Do not replace the existing website, wildcard tunnel, or `tunnel` A/AAAA records.

`HTTPS` (type 65) records with the same content are also suitable. If choosing that variant, Cloudflare requires every A/AAAA/CNAME record at that exact discovery owner to be DNS-only for a manual HTTPS record to be served. The SVCB variant avoids relying on automatically synthesized HTTPS records. Keep the target as the actual website hostname: `.` would mean the discovery owner itself, such as `_mcp._agents.proxvn.io.vn`, rather than `proxvn.io.vn`.

DNS provides host, port, and transport. HTTP paths and available tools remain discoverable through the website's `/.well-known/ai-catalog.json` and MCP discovery documents. There is no standard SVCB `endpoint` parameter that can be invented to encode a URL path. DNS-AID permits experimental parameters only in numeric `keyNNNNN` form with separately agreed semantics; no custom parameter is needed for this record. Do not publish `_mcp` for a local stdio-only MCP server, or `_a2a` without an A2A implementation. Those names should be advertised only after a corresponding remotely reachable service exists.

## Complete DNSSEC at Cloudflare and the registrar

1. Open the `proxvn.io.vn` zone in Cloudflare, then **DNS > Settings > DNSSEC > Enable DNSSEC**. Cloudflare signs the zone and generates DNSKEY and DS values.
2. Copy the **generated** key tag, algorithm, digest type, and digest from Cloudflare's **DS record** dialog. Do not copy a DS value from another domain or hard-code one from an example.
3. In the domain registrar's DNSSEC settings for `proxvn.io.vn`, submit those exact DS values to the registry. If the registrar has no DNSSEC controls, request DS publication for the `proxvn.io.vn` delegation through its support channel. This DS belongs in the **parent `io.vn` zone**, not as an ordinary record inside the Cloudflare `proxvn.io.vn` zone. Cloudflare's default algorithm is normally 13 (ECDSA P-256/SHA-256); use the actual values from the dialog.
4. Wait for parent DS and negative-cache TTLs to expire, then verify with both resolvers below. DNSKEY publication alone is insufficient. The readiness scan needs authenticated discovery answers (`AD=true`).

These operations require access to the Cloudflare zone and domain registrar. Repository changes and a website deploy do not enable DNSSEC. If rolling back, remove the parent DS first and keep Cloudflare signing enabled until the DS TTL has expired; disabling signing while resolvers still have the DS can cause SERVFAIL.

## Verify without credentials

The standard-library checker makes four read-only HTTPS DNS queries and checks the parent DS, zone DNSKEY, and index discovery owner. It requires the record to target the actual website, provide an HTTP ALPN, and return `AD=true` from the selected validating resolver:

```sh
python3 scripts/check-agent-dns.py --domain proxvn.io.vn
python3 scripts/check-agent-dns.py --domain proxvn.io.vn --resolver google
python3 scripts/check-agent-dns.py --domain proxvn.io.vn --json
python3 -m unittest discover -s scripts/tests -p test_agent_dns.py
```

Exit code `0` means the checks passed, `1` means a DNS configuration requirement failed, and `2` means a resolver/network response could not be assessed. `--timeout` controls seconds per request. `--domain` must be the apex zone and actual HTTPS service hostname; for other deployment shapes adapt the records and verification rather than using this project-specific profile unchanged.

The checker trusts the named resolver's validation result over normal certificate-verified HTTPS; it does not implement cryptographic DNSSEC validation locally. It checks the DNS transport profile, not MCP behavior, URL paths, TLS endpoint reachability, every RFC 9460 constraint, or complete DNS-AID conformance. Existing RRSIG records alone never count as a successful check. Run the HTTP/MCP tests and rescan the deployed website after DNS propagation.

References: [DNS-AID draft-01 sections 4.4.1–4.4.3](https://www.ietf.org/archive/id/draft-mozleywilliams-dnsop-dnsaid-01.html), [RFC 9460](https://www.rfc-editor.org/rfc/rfc9460.html), [Cloudflare DNSSEC setup and rollback](https://developers.cloudflare.com/dns/dnssec/), [Cloudflare SVCB/HTTPS record behavior](https://developers.cloudflare.com/dns/manage-dns-records/reference/dns-record-types/#svcb-and-https).
