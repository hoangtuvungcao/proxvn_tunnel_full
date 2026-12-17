#!/usr/bin/env python3
"""Offline checks for DNSSEC gating and false discovery positives."""
import argparse
import importlib.util
import io
import json
import pathlib
import unittest
from unittest.mock import patch


ROOT = pathlib.Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("agent_dns", ROOT / "scripts/check-agent-dns.py")
DNS = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(DNS)
DOMAIN = "example.com"


def response(name, rrtype, data=None, ad=True, status=0):
    result = {"Status": status, "AD": ad, "CD": False, "TC": False,
              "Question": [{"name": name + ".", "type": DNS.TYPES[rrtype]}]}
    if data:
        result["Answer"] = [{"name": name + ".", "type": DNS.TYPES[rrtype], "data": data}]
    return result


def signed_deployment():
    records = {(DOMAIN, "DS"): response(DOMAIN, "DS", "2371 13 2 ABCDEF"),
               (DOMAIN, "DNSKEY"): response(DOMAIN, "DNSKEY", "257 3 13 ABCDEF")}
    for service in ("index",):
        name = f"_{service}._agents.{DOMAIN}"
        records[(name, "SVCB")] = response(name, "SVCB", '1 example.com. alpn="h2,http/1.1" port=443 mandatory=alpn,port')
        records[(name, "HTTPS")] = response(name, "HTTPS")
    return records


class AgentDNSTests(unittest.TestCase):
    def test_signed_service_and_delegation_pass(self):
        self.assertTrue(all(check["pass"] for check in DNS.assess_dns(DOMAIN, signed_deployment())))

    def test_signed_https_is_also_supported(self):
        records = signed_deployment()
        for service in ("index",):
            name = f"_{service}._agents.{DOMAIN}"
            records[(name, "SVCB")] = response(name, "SVCB")
            records[(name, "HTTPS")] = response(name, "HTTPS", '1 example.com. alpn="h2"')
        self.assertTrue(all(check["pass"] for check in DNS.assess_dns(DOMAIN, records)))

    def test_unsigned_records_never_pass_even_with_rrsig(self):
        records = signed_deployment()
        for result in records.values():
            result["AD"] = False
            result.setdefault("Answer", []).append({"name": DOMAIN, "type": 46, "data": "signature"})
        self.assertTrue(all(not check["pass"] for check in DNS.assess_dns(DOMAIN, records)))

    def test_wildcard_https_does_not_establish_website_endpoint(self):
        records = signed_deployment()
        for service in ("index",):
            name = f"_{service}._agents.{DOMAIN}"
            records[(name, "SVCB")] = response(name, "SVCB")
            records[(name, "HTTPS")] = response(name, "HTTPS", '1 . alpn=h3,h2 ipv4hint=192.0.2.10')
        checks = DNS.assess_dns(DOMAIN, records)
        self.assertFalse(checks[2]["pass"])
        self.assertIn("actual HTTPS service", checks[2]["detail"])

    def test_missing_parent_ds_requires_registrar_action(self):
        records = signed_deployment()
        records[(DOMAIN, "DS")] = response(DOMAIN, "DS")
        checks = DNS.assess_dns(DOMAIN, records)
        self.assertFalse(checks[1]["pass"])
        self.assertIn("registrar", checks[1]["detail"])

    def test_bogus_or_unrelated_answers_fail(self):
        records = signed_deployment()
        index = f"_index._agents.{DOMAIN}"
        records[(index, "SVCB")]["Status"] = 2
        checks = DNS.assess_dns(DOMAIN, records)
        self.assertFalse(checks[2]["pass"])
        self.assertIn("status 2", checks[2]["detail"])
        records[(index, "SVCB")]["Status"] = 0
        records[(index, "SVCB")]["Answer"][0]["name"] = "unrelated.example.com"
        self.assertFalse(DNS.assess_dns(DOMAIN, records)[2]["pass"])

    def test_alias_and_invalid_service_parameters_are_rejected(self):
        for data in ('0 example.com. alpn=h2', '1 example.com. port=443',
                     '1 example.com. alpn=h2 port=80', '1 example.com. alpn=h2 alpn=h3',
                     '1 example.com. alpn=h2 mandatory=port', '1 example.com. alpn="h2',
                     '65536 example.com. alpn=h2'):
            with self.subTest(data=data):
                self.assertIsNotNone(DNS.service_record_problem(data, DOMAIN))

    def test_resolver_query_requests_validation_and_rejects_disabled_validation(self):
        answer = response(DOMAIN, "DS", "2371 13 2 ABCDEF")
        with patch.object(DNS.urllib.request, "urlopen") as urlopen:
            urlopen.return_value.__enter__.return_value.read.return_value = json.dumps(answer).encode()
            result = DNS.query_dns("cloudflare", DOMAIN, "DS", 5)
            self.assertTrue(result["AD"])
            url = urlopen.call_args.args[0].full_url
            self.assertIn("do=true", url)
            self.assertIn("cd=false", url)
            answer["CD"] = True
            urlopen.return_value.__enter__.return_value.read.return_value = json.dumps(answer).encode()
            with self.assertRaisesRegex(ValueError, "validation disabled"):
                DNS.query_dns("cloudflare", DOMAIN, "DS", 5)

    def test_transport_error_exits_unknown_and_does_not_pass(self):
        with patch.object(DNS, "query_dns", side_effect=OSError("network unavailable")):
            with patch("sys.stdout", new_callable=io.StringIO) as output:
                code = DNS.main(["--domain", DOMAIN, "--json"])
        self.assertEqual(code, 2)
        report = json.loads(output.getvalue())
        self.assertFalse(report["pass"])
        self.assertEqual(len(report["errors"]), 4)

    def test_cli_rejects_urls_and_unbounded_timeouts(self):
        self.assertEqual(DNS.domain_name("ProxVN.io.vn."), "proxvn.io.vn")
        for domain in ("https://example.com", "example.com:443", "example.com?cd=true", "a..com"):
            with self.subTest(domain=domain), self.assertRaises(argparse.ArgumentTypeError):
                DNS.domain_name(domain)
        for value in ("0", "-1", "nan", "inf"):
            with self.subTest(timeout=value), self.assertRaises(argparse.ArgumentTypeError):
                DNS.positive_timeout(value)


if __name__ == "__main__":
    unittest.main()
