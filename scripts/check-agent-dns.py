#!/usr/bin/env python3
"""Read-only DNS-AID preflight for ProxVN's index discovery record.

DNSSEC validation is delegated to a named public validating resolver over HTTPS.
This is a focused deployment check, not a complete RFC 9460 or DNSSEC validator.
No provider credentials or third-party Python packages are needed.
"""
import argparse
import concurrent.futures
import json
import math
import re
import shlex
import sys
import urllib.parse
import urllib.request


RESOLVERS = {
    "cloudflare": "https://cloudflare-dns.com/dns-query",
    "google": "https://dns.google/resolve",
}
TYPES = {"DS": 43, "DNSKEY": 48, "SVCB": 64, "HTTPS": 65}
HTTP_ALPNS = {"h2", "h3", "http/1.1"}


def domain_name(value):
    """Accept an apex DNS zone, never a URL, port, or arbitrary query string."""
    try:
        value = value.rstrip(".").encode("idna").decode("ascii").lower()
    except UnicodeError as exc:
        raise argparse.ArgumentTypeError("invalid DNS zone name") from exc
    labels = value.split(".")
    if len(value) > 253 or len(labels) < 2 or any(
        not re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?", label)
        for label in labels
    ):
        raise argparse.ArgumentTypeError("use an apex DNS zone, for example proxvn.io.vn")
    return value


def positive_timeout(value):
    try:
        timeout = float(value)
    except ValueError as exc:
        raise argparse.ArgumentTypeError("timeout must be a positive number") from exc
    if not math.isfinite(timeout) or timeout <= 0:
        raise argparse.ArgumentTypeError("timeout must be a positive number")
    return timeout


def query_dns(resolver, name, rrtype, timeout):
    query = urllib.parse.urlencode({
        "name": name, "type": TYPES[rrtype], "do": "true", "cd": "false",
    })
    request = urllib.request.Request(
        RESOLVERS[resolver] + "?" + query,
        headers={"Accept": "application/dns-json", "User-Agent": "ProxVN-DNS-preflight/1"},
    )
    with urllib.request.urlopen(request, timeout=timeout) as response:
        raw = response.read(1024 * 1024 + 1)
    if len(raw) > 1024 * 1024:
        raise ValueError("resolver response exceeds 1 MiB")
    result = json.loads(raw)
    if not isinstance(result, dict) or type(result.get("Status")) is not int:
        raise ValueError("resolver did not return a DNS JSON response")
    questions = result.get("Question", [])
    if not isinstance(questions, list) or not isinstance(result.get("Answer", []), list):
        raise ValueError("resolver returned malformed question/answer sections")
    if not any(
        isinstance(question, dict)
        and isinstance(question.get("name"), str)
        and question["name"].rstrip(".").lower() == name.lower()
        and question.get("type") == TYPES[rrtype]
        for question in questions
    ):
        raise ValueError("resolver response does not match the requested question")
    if result.get("TC") is True:
        raise ValueError("resolver returned a truncated DNS response")
    if result.get("CD") is True:
        raise ValueError("resolver returned a response with validation disabled")
    return result


def answers(result, name, rrtype):
    # A CNAME or unrelated additional record is not proof for this owner/RRset.
    return [record.get("data", "") for record in result.get("Answer", [])
            if isinstance(record, dict)
            and isinstance(record.get("name"), str)
            and record["name"].rstrip(".").lower() == name.lower()
            and record.get("type") == TYPES[rrtype]
            and isinstance(record.get("data"), str)]


def service_record_problem(data, target):
    """Check our HTTPS service profile, including the real website target.

    Cloudflare's wildcard HTTPS answers often say `1 . alpn=h3,h2 ...`.
    At an _agents name, `.` targets that discovery owner, not the website.
    Such an answer does not establish a route to ProxVN's catalog or MCP.
    """
    try:
        fields = shlex.split(data)
        if len(fields) < 3 or not 1 <= int(fields[0]) <= 65535:
            return "requires a ServiceMode priority between 1 and 65535"
        if fields[1].rstrip(".").lower() != target:
            return f"target must be {target}. (the actual HTTPS service), received {fields[1]}"
        params = {}
        for field in fields[2:]:
            key, _, value = field.partition("=")
            if key in params:
                return f"duplicate SvcParam {key}"
            params[key] = value
        if not (set(params.get("alpn", "").split(",")) & HTTP_ALPNS):
            return "requires an HTTP alpn such as h2 or http/1.1"
        if "port" in params and int(params["port"]) != 443:
            return "ProxVN's public HTTPS endpoint requires port 443"
        mandatory = params.get("mandatory", "").split(",") if "mandatory" in params else []
        if any(not key or key == "mandatory" or key not in params for key in mandatory):
            return "mandatory refers to a missing or invalid SvcParam"
    except (ValueError, TypeError):
        return "malformed ServiceMode record"
    return None


def assess_dns(domain, responses):
    """Return operator-facing checks from resolver responses; usable offline."""
    checks = []
    for rrtype, guidance in (
        ("DNSKEY", "enable zone signing in Cloudflare DNS > Settings > DNSSEC"),
        ("DS", "publish Cloudflare's generated DS through the domain registrar"),
    ):
        result = responses[(domain, rrtype)]
        records = answers(result, domain, rrtype)
        if result["Status"] != 0:
            detail = f"DNS status {result['Status']} (SERVFAIL=2 can indicate broken DNSSEC)"
        elif not records:
            detail = f"no {rrtype} answer; {guidance}"
        elif result.get("AD") is not True:
            detail = f"{rrtype} exists but the validating resolver did not return AD=true"
        else:
            detail = f"{len(records)} {rrtype} answer(s), AD=true"
        checks.append({"name": f"DNSSEC {rrtype}", "pass": bool(
            result["Status"] == 0 and records and result.get("AD") is True
        ), "detail": detail})

    for service in ("index",):
        owner = f"_{service}._agents.{domain}"
        problems = []
        passed = False
        for rrtype in ("SVCB", "HTTPS"):
            result = responses[(owner, rrtype)]
            if result["Status"] != 0:
                problems.append(f"{rrtype}: DNS status {result['Status']}")
                continue
            records = answers(result, owner, rrtype)
            if not records:
                problems.append(f"{rrtype}: no answer")
                continue
            if result.get("AD") is not True:
                problems.append(f"{rrtype}: DNSSEC not validated (AD is not true)")
            for record in records:
                problem = service_record_problem(record, domain)
                if problem:
                    problems.append(f"{rrtype}: {problem}")
                elif result.get("AD") is True:
                    passed = True
        checks.append({"name": owner, "pass": passed, "detail": (
            "ServiceMode record targets the website, HTTP alpn present, AD=true"
            if passed else "; ".join(dict.fromkeys(problems))
        )})
    return checks


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--domain", type=domain_name, default="proxvn.io.vn", help="apex DNS zone (default: proxvn.io.vn)")
    parser.add_argument("--resolver", choices=RESOLVERS, default="cloudflare")
    parser.add_argument("--timeout", type=positive_timeout, default=10, help="seconds per HTTPS query (default: 10)")
    parser.add_argument("--json", action="store_true", help="print machine-readable results")
    args = parser.parse_args(argv)
    queries = [(args.domain, "DNSKEY"), (args.domain, "DS")]
    queries.extend((f"_{service}._agents.{args.domain}", rrtype)
                   for service in ("index",) for rrtype in ("SVCB", "HTTPS"))
    responses, errors = {}, []
    with concurrent.futures.ThreadPoolExecutor(max_workers=len(queries)) as pool:
        pending = {pool.submit(query_dns, args.resolver, name, rrtype, args.timeout): (name, rrtype)
                   for name, rrtype in queries}
        for future in concurrent.futures.as_completed(pending):
            name, rrtype = pending[future]
            try:
                responses[(name, rrtype)] = future.result()
            except (OSError, ValueError, TypeError) as exc:
                errors.append(f"{name} {rrtype}: {exc}")
    checks = [] if errors else assess_dns(args.domain, responses)
    report = {"domain": args.domain, "resolver": args.resolver,
              "pass": bool(checks) and all(check["pass"] for check in checks),
              "checks": checks, "errors": sorted(errors)}
    if args.json:
        print(json.dumps(report, indent=2))
    else:
        print(f"Read-only DNS-AID check for {args.domain} via {args.resolver}")
        for check in checks:
            print(f"{'PASS' if check['pass'] else 'FAIL'} {check['name']}: {check['detail']}")
        for error in sorted(errors):
            print(f"ERROR {error}")
        print("See docs/AGENT-DNS.md for setup and the limits of this check.")
    return 2 if errors else (0 if report["pass"] else 1)


if __name__ == "__main__":
    sys.exit(main())
