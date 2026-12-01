#!/usr/bin/env python3
"""Run isolated real-browser QA without touching a real server or user database.

Usage from the checkout: python3 scripts/browser-smoke.py
Add --update-screenshots to refresh the synthetic Console documentation images
(requires Pillow). Normal runs write preview images only under /tmp.
Requires the Python Playwright package and either its installed Firefox browser
(`python3 -m playwright install firefox`) or /usr/bin/google-chrome. Every request
is fulfilled from src/frontend or an in-memory fixture. Login names, passwords,
API keys, publisher IDs and example.test addresses below are synthetic fixtures.
No real ads, email, analytics or IndexNow requests are sent. JSON results print
to stdout; preview screenshots are written under /tmp/proxvn-*.png. An assertion,
uncaught page error or unexpected console error makes the command exit nonzero.
"""
import asyncio
import copy
import json
import mimetypes
import pathlib
import re
import sys
import traceback
from urllib.parse import urlparse, unquote

from playwright.async_api import async_playwright

ROOT = pathlib.Path(__file__).resolve().parent.parent / 'src' / 'frontend'
PROJECT = ROOT.parent.parent
BASE = 'http://127.0.0.1:18764'
REPORT = {'passed': [], 'failed': [], 'js_errors': [], 'console_errors': [], 'expected_network_errors': [], 'requests': []}
SETTINGS = {
    'ads_enabled': False, 'adsense_client': '', 'ads_txt': '', 'ad_slots': {},
    'analytics_id': '', 'google_verification': '', 'bing_verification': '',
    'allow_registration': True, 'max_tunnels_per_user': 5, 'max_subdomains_per_user': 3,
    'subdomain_idle_days': 30, 'require_email_verification': False,
    'security_alerts': {'new_login': True, 'password_changed': True, 'api_key': True},
    'sponsor': {'active': False, 'label': 'Sponsor', 'text': '', 'url': ''},
    'announcement': {'active': False, 'text': '', 'url': '', 'level': 'info'},
    'contact_email': 'support@example.test', 'abuse_email': 'abuse@example.test', 'donate_url': ''
}
USERS = [{'id': 1, 'username': 'qaadmin', 'email': 'qa@example.test', 'role': 'admin', 'created_at': '2026-11-30T08:00:00Z'}] + [
    {'id': n + 2, 'username': f'user{n:02d}', 'email': f'user{n:02d}@example.test', 'role': 'admin' if n % 7 == 0 else 'user', 'created_at': '2026-10-20T08:00:00Z'} for n in range(32)
]
TUNNELS = [{'id': 'test-http', 'owner': 'user00', 'protocol': 'http', 'public': 'https://demo.example.test', 'target': '127.0.0.1:3000', 'remote_ip': '192.0.2.5', 'client_version': '2.0.0', 'bytes_up': 10400, 'bytes_down': 53000, 'active_conns': 1, 'total_conns': 15, 'connected_at': 1796025600}]
PORTS = {'start': 10000, 'end': 11000, 'total': 1001, 'available': 997, 'in_use': 1, 'excluded': 2, 'excluded_list': '10010, 10011', 'host_busy': 1, 'host_busy_ports': [10080]}
PUBLIC_LIMITS = {'tunnels_per_account': 5, 'reserved_names_per_account': 3, 'reserved_name_idle_days': 30}
OVERVIEW = {
    'system': {'mem_total': 4 * 1024**3, 'mem_available': 3 * 1024**3, 'cpu_percent': 7.5, 'proc_cpu_percent': 1.2, 'load1': .2, 'load5': .1, 'load15': .1, 'proc_rss': 65000000, 'heap_alloc': 15000000, 'goroutines': 15, 'host_uptime': 3000, 'go_version': 'go1.25.0', 'num_cpu': 4, 'open_fds': 20, 'num_gc': 3, 'disk_free': 100000000000, 'disk_total': 150000000000},
    'traffic': {'active_connections': 1, 'udp_sessions': 0, 'total_connections': 15, 'total_bytes_up': 10400, 'total_bytes_down': 53000},
    'ports': PORTS, 'tunnels': {'total': 1, 'by_protocol': {'http': 1, 'tcp': 0, 'udp': 0}}, 'blocked': 0,
    'server': {'version': '2.0.0-qa', 'tunnel_addr': 'tunnel.example.test:4443', 'http_enabled': True, 'http_domain': 'example.test', 'site_domain': 'example.test', 'public_host': 'tunnel.example.test', 'cert_pin': 'a' * 64, 'max_tunnels_per_ip': 5, 'uptime_seconds': 2000}
}

class Harness:
    def __init__(self):
        self.settings = copy.deepcopy(SETTINGS)
        self.users = copy.deepcopy(USERS)
        self.public = {'allow_registration': True, 'contact_email': 'support@example.test', 'abuse_email': 'abuse@example.test', 'limits': copy.deepcopy(PUBLIC_LIMITS)}
        self.api_calls = []
        self.ad_calls = []
        self.ad_mode = 'filled'
        self.hold_save = None
        self.save_started = asyncio.Event()
        self.fail_save = False
        self.fail_settings_once = False
        self.fail_profile_once = False
        self.fail_display_name_once = False
        self.role = 'admin'
        self.profile = {
            'display_name': 'QA Admin', 'pending_email': None,
            'lang': 'en', 'marketing_opt_in': False,
            'avatar': None,
        }
        self.profile_avatar = b''
        self.connection = {
            'tunnel_host': 'tunnel.example.test', 'tunnel_port': 8882, 'public_host': 'public.example.test',
            'current_cert_pin': 'a' * 64, 'next_cert_pin': '', 'installed_cert_pin': 'a' * 64,
            'discovery_url': 'https://example.test/api/public/connection', 'discovery_ready': True,
        }
        self.fail_connection_save = False

    async def route(self, route):
        req = route.request
        u = urlparse(req.url)
        path = unquote(u.path)
        if u.hostname != '127.0.0.1':
            if u.hostname == 'pagead2.googlesyndication.com':
                self.ad_calls.append(req.url)
                if self.ad_mode == 'scriptfail':
                    return await route.abort('failed')
                status = 'unfilled' if self.ad_mode == 'unfilled' else 'filled'
                body = "window.adsbygoogle={push:function(){document.querySelectorAll('ins.adsbygoogle').forEach(function(i){i.setAttribute('data-ad-status','" + status + "');});}};"
                return await route.fulfill(content_type='application/javascript', body=body)
            # No real production, analytics, font or other external network requests.
            return await route.fulfill(status=200, body='', content_type='text/css' if path.endswith('/css2') else 'text/plain')
        if path.startswith('/api/'):
            # Multipart avatar uploads are intentionally not decoded as JSON.
            # Keep JSON fixtures strict while retaining enough raw request data
            # to validate the synthetic MIME/size cases below.
            try:
                raw_post = req.post_data_buffer or b''
            except Exception:
                raw_post = b''
            try:
                data = req.post_data_json if 'application/json' in req.headers.get('content-type', '').lower() else None
            except Exception:
                data = None
            self.api_calls.append({'method': req.method, 'path': path, 'body': data})
            method = req.method
            out = None
            status = 200
            if path == '/api/public/site': out = self.public
            elif path == '/api/public/stats': out = {'online': True}
            elif path == '/api/auth/login': out = {'token': 'qa-mock-token', 'username': 'qaadmin', 'role': 'admin'}
            elif path == '/api/profile/avatar' and method == 'GET':
                if not self.profile_avatar:
                    return await route.fulfill(status=404, content_type='application/json', body=json.dumps({'error': 'No avatar'}))
                return await route.fulfill(status=200, content_type='image/jpeg', headers={'Cache-Control': 'no-store'}, body=self.profile_avatar)
            elif path == '/api/profile/avatar' and method == 'POST':
                content_type = req.headers.get('content-type', '').lower()
                # Playwright sends the complete multipart body to the route;
                # checking its part headers catches accidental GIF/SVG uploads
                # without making the fixture depend on a multipart parser.
                is_image = b'content-type: image/jpeg' in raw_post.lower() or b'content-type: image/png' in raw_post.lower()
                if 'multipart/form-data' not in content_type or not is_image:
                    return await route.fulfill(status=415, content_type='application/json', body=json.dumps({'error': 'Avatar must be JPEG or PNG'}))
                if len(raw_post) > 2 * 1024 * 1024 + 8192:
                    return await route.fulfill(status=413, content_type='application/json', body=json.dumps({'error': 'Avatar is too large'}))
                self.profile_avatar = b'\xff\xd8\xff\xe0QA avatar\xff\xd9'
                self.profile['avatar'] = True
                return await route.fulfill(status=200, content_type='application/json', body=json.dumps({'avatar_url': '/api/profile/avatar'}))
            elif path == '/api/profile/avatar' and method == 'DELETE':
                self.profile_avatar = b''
                self.profile['avatar'] = None
                out = {'success': True}
            elif path == '/api/profile/display-name' and method == 'PUT':
                if self.fail_display_name_once:
                    self.fail_display_name_once = False
                    return await route.fulfill(status=503, content_type='application/json', body=json.dumps({'error': 'QA display-name save unavailable'}))
                assert isinstance(data, dict) and set(data) == {'display_name'}, 'display name save body must be explicit'
                self.profile['display_name'] = str(data['display_name'])
                out = {'display_name': self.profile['display_name']}
            elif path == '/api/profile/prefs' and method == 'PUT':
                assert isinstance(data, dict) and set(data) == {'lang', 'marketing_opt_in'}, 'profile preferences body must be explicit'
                assert data['lang'] in ('vi', 'en')
                self.profile.update({'lang': data['lang'], 'marketing_opt_in': bool(data['marketing_opt_in'])})
                out = {'lang': self.profile['lang'], 'marketing_opt_in': self.profile['marketing_opt_in']}
            elif path == '/api/profile/email' and method == 'PUT':
                assert isinstance(data, dict) and set(data) == {'email', 'password'}, 'email change body must include email and password only'
                self.profile['pending_email'] = data['email']
                out = {'pending_email': self.profile['pending_email']}
            elif path == '/api/profile/email' and method == 'DELETE':
                self.profile['pending_email'] = None
                out = {'success': True}
            elif path == '/api/profile/export' and method == 'GET':
                export = {
                    'username': self.users[0]['username'], 'email': self.users[0]['email'],
                    'display_name': self.profile['display_name'], 'pending_email': self.profile['pending_email'],
                    'lang': self.profile['lang'], 'marketing_opt_in': self.profile['marketing_opt_in'],
                }
                return await route.fulfill(status=200, content_type='application/json', headers={'Content-Disposition': 'attachment; filename="proxvn-account-data.json"'}, body=json.dumps(export))
            elif path == '/api/profile':
                if self.fail_profile_once:
                    self.fail_profile_once = False
                    return await route.fulfill(status=503, content_type='application/json', body=json.dumps({'error': 'QA profile temporarily unavailable'}))
                out = {**self.users[0], 'role': self.role, 'api_key': 'mock-key', 'email_verified': True,
                       'display_name': self.profile['display_name'],
                       'avatar_url': '/api/profile/avatar' if self.profile['avatar'] else None,
                       'pending_email': self.profile['pending_email'],
                       'lang': self.profile['lang'], 'marketing_opt_in': self.profile['marketing_opt_in']}
            elif path == '/api/admin/overview': out = OVERVIEW
            elif path == '/api/admin/tunnels': out = TUNNELS
            elif path == '/api/admin/history': out = [{'t': 1796025600 + n * 5, 'up': n * 1000, 'down': n * 2000, 'tunnels': 1} for n in range(10)]
            elif path == '/api/admin/connection-settings':
                if self.role != 'admin':
                    return await route.fulfill(status=403, content_type='application/json', body=json.dumps({'error': 'Forbidden'}))
                if method == 'PUT':
                    if self.fail_connection_save:
                        return await route.fulfill(status=503, content_type='application/json', body=json.dumps({'error': 'QA connection save unavailable'}))
                    allowed = {'tunnel_host', 'tunnel_port', 'public_host', 'current_cert_pin', 'next_cert_pin'}
                    assert set(data) == allowed, 'connection save must use only writable fields'
                    self.connection.update(copy.deepcopy(data))
                out = self.connection
            elif path == '/api/admin/users' and method == 'GET': out = self.users
            elif path == '/api/admin/users' and method == 'POST':
                user = {**data, 'id': 100, 'created_at': '2026-11-30T08:00:00Z'}
                self.users.append(user)
                out = user
            elif re.match(r'/api/admin/users/\d+/role$', path):
                uid = int(path.split('/')[-2])
                for user in self.users:
                    if user['id'] == uid: user['role'] = data['role']
                out = {'success': True}
            elif re.match(r'/api/admin/users/\d+/api-key$', path): out = {'api_key': 'qa-new-mock-key'}
            elif re.match(r'/api/admin/users/\d+$', path) and method == 'DELETE':
                self.users = [x for x in self.users if x['id'] != int(path.split('/')[-1])]
                out = {'success': True}
            elif path == '/api/admin/site-settings' and method == 'GET':
                if self.fail_settings_once:
                    self.fail_settings_once = False
                    return await route.fulfill(status=503, content_type='application/json', body=json.dumps({'error': 'QA settings temporarily unavailable'}))
                out = self.settings
            elif path == '/api/admin/site-settings' and method == 'PUT':
                self.save_started.set()
                if self.hold_save: await self.hold_save.wait()
                if self.fail_save:
                    return await route.fulfill(status=503, content_type='application/json', body=json.dumps({'error': 'QA save temporarily unavailable'}))
                self.settings = copy.deepcopy(data)
                out = self.settings
            elif path == '/api/admin/site-readiness': out = {'canonical_base': 'https://example.test', 'public_pages': 66, 'checks': [{'status': 'pass', 'message': 'Canonical URLs, sitemap and legal pages are available.'}, {'status': 'warn', 'message': 'Ads disabled until publisher is configured.'}]}
            elif path == '/api/admin/mail': out = {'enabled': True, 'from': 'noreply@example.test'}
            elif path == '/api/admin/mail/test': out = {'to': data.get('to') or 'qa@example.test'}
            elif path == '/api/admin/seo/indexnow': out = {'urls': 66}
            elif path == '/api/admin/blocks': out = {}
            elif path == '/api/admin/ports': out = PORTS
            elif path == '/api/admin/subdomains': out = [{'subdomain': 'reserved-demo', 'username': 'user00', 'created_at': '2026-10-20T08:00:00Z'}]
            elif path == '/api/me/summary': out = {'server': {**OVERVIEW['server'], 'discovery_url': self.connection['discovery_url']}, 'limits': {'tunnels': 5, 'subdomains': 3}, 'tunnels': TUNNELS, 'subdomains': [{'subdomain': 'reserved-demo', 'created_at': '2026-10-20T08:00:00Z'}]}
            else:
                REPORT['requests'].append({'unhandled': path, 'method': method})
                out = {'success': True}
            return await route.fulfill(status=status, content_type='application/json', body=json.dumps(out))
        local = ROOT / path.lstrip('/')
        if path.endswith('/'): local /= 'index.html'
        if not local.is_file() and not local.suffix: local = local.with_suffix('.html')
        if not local.is_file(): return await route.fulfill(status=404, content_type='text/plain', body='QA local resource not found')
        body = local.read_bytes()
        if local.suffix in ('.html', '.js', '.css', '.svg', '.json', '.webmanifest', '.xml', '.txt'):
            body = body.replace(b'__SITE_DOMAIN__', b'example.test').replace(b'__HTTP_DOMAIN__', b'example.test').replace(b'__TUNNEL_HOST__', b'tunnel.example.test').replace(b'__VERSION__', b'2.0.0-qa').replace(b'__YEAR__', b'2026')
        return await route.fulfill(status=200, content_type=mimetypes.guess_type(str(local))[0] or 'application/octet-stream', body=body)

def ok(label, detail=None): REPORT['passed'].append({'test': label, 'detail': detail})
def fail(label, detail=None): REPORT['failed'].append({'test': label, 'detail': detail})

async def check(label, fn):
    try:
        detail = await fn()
        ok(label, detail)
    except Exception as exc:
        fail(label, str(exc))

async def overflow(page):
    return await page.evaluate("""() => ({viewport: innerWidth, width: document.documentElement.scrollWidth, offenders: Array.from(document.querySelectorAll('body *')).filter(e=>{let r=e.getBoundingClientRect();return r.width>0&&(r.right>innerWidth+1||r.left < -1)&&getComputedStyle(e).position!=='fixed'&&!e.closest('.skip, .scroll-x, .table-wrap, .docs-nav, .tabs, pre, .side, .mobile-nav');}).slice(0,8).map(e=>({tag:e.tagName,cls:e.className,text:e.textContent.slice(0,80),right:Math.round(e.getBoundingClientRect().right)}))})""")

GUIDE_PATHS = [prefix + path for prefix in ('', '/vi') for path in (
    '/docs/client', '/docs/self-host', '/blog/run-client', '/blog/self-host-server',
)]

async def public_status_and_limits(page, harness, path):
    language = 'vi' if path.startswith('/vi/') else 'en'
    status = 'Dịch vụ đang phản hồi' if language == 'vi' else 'Service is responding'
    fallback = 'Xem trong tài khoản' if language == 'vi' else 'Check your account'
    before = len(harness.api_calls)
    original = copy.deepcopy(harness.public)
    try:
        harness.public['limits'] = copy.deepcopy(PUBLIC_LIMITS)
        await page.goto(BASE + path, wait_until='networkidle')
        labels = [text.strip() for text in await page.locator('[data-status]').all_text_contents()]
        assert labels and all(label == status for label in labels), {'expected': status, 'labels': labels}
        expected = {**PUBLIC_LIMITS, 'reserved_name_idle_days': '30 ngày' if language == 'vi' else '30 days'}
        for key, value in expected.items():
            element = page.locator('[data-policy="' + key + '"]')
            assert await element.count() == 1, 'missing or repeated policy field: ' + key
            assert (await element.inner_text()).strip() == str(value), {'key': key, 'expected': value, 'actual': await element.inner_text()}
        assert await page.locator('[data-stat]').count() == 0, 'public homepage must not render operational telemetry'
        assert await page.locator('img[src*="/screens/console-"]').count() == 0, 'public homepage must not show account/system screenshots'

        # A zero is an explicit policy value, not a missing value or a promise
        # of unlimited service availability. Check both localized meanings.
        harness.public['limits'] = dict.fromkeys(PUBLIC_LIMITS, 0)
        await page.reload(wait_until='networkidle')
        no_cap = 'Không đặt giới hạn số lượng' if language == 'vi' else 'No numeric limit set'
        no_expiry = 'Không tự thu hồi theo thời gian không dùng' if language == 'vi' else 'No automatic expiry for inactivity'
        for key in ('tunnels_per_account', 'reserved_names_per_account'):
            assert (await page.locator('[data-policy="' + key + '"]').inner_text()).strip() == no_cap
        assert (await page.locator('[data-policy="reserved_name_idle_days"]').inner_text()).strip() == no_expiry

        # Malformed server data must leave the cautious document fallback.
        harness.public['limits'] = {'tunnels_per_account': 'unlimited', 'reserved_names_per_account': -1, 'reserved_name_idle_days': 1.5}
        await page.reload(wait_until='networkidle')
        for key in PUBLIC_LIMITS:
            assert (await page.locator('[data-policy="' + key + '"]').inner_text()).strip() == fallback
        calls = harness.api_calls[before:]
        assert not any(call['path'].startswith('/api/admin/') for call in calls), 'public homepage requested a private administrative API'
        return {'language': language, 'service_labels': len(labels), 'policy_keys': list(PUBLIC_LIMITS), 'zero_policy': True, 'invalid_policy_fallback': True, 'admin_requests': False}
    finally:
        harness.public = original

async def guide_layout_and_anchors(page, path, width):
    await page.set_viewport_size({'width': width, 'height': 1000 if width > 375 else 812})
    response = await page.goto(BASE + path, wait_until='networkidle')
    assert response and response.status == 200, 'guide was not generated: ' + path
    language = 'vi' if path.startswith('/vi/') else 'en'
    assert await page.locator('html').get_attribute('lang') == language
    assert await page.locator('article.prose h1').count() == 1, 'guide needs one article title'
    anchors = await page.locator('article.prose').evaluate("""article => {
      const headings = Array.from(article.querySelectorAll('h2'));
      const links = Array.from(article.querySelectorAll('a[href^="#"]')).filter(a => a.hash.length > 1);
      const ids = Array.from(document.querySelectorAll('[id]')).map(e => e.id);
      return {
        headings: headings.length,
        missingHeadingIDs: headings.filter(h => !h.id).map(h => h.textContent.trim()),
        duplicateIDs: ids.filter((id, i) => ids.indexOf(id) !== i),
        links: links.map(a => {
          const id = decodeURIComponent(a.hash.slice(1)), target = document.getElementById(id);
          return {id, heading: !!target && /^H[2-6]$/.test(target.tagName)};
        })
      };
    }""")
    assert anchors['headings'] >= 3, 'guide needs section headings'
    assert not anchors['missingHeadingIDs'], anchors['missingHeadingIDs']
    assert not anchors['duplicateIDs'], anchors['duplicateIDs']
    assert anchors['links'], 'guide needs a linked table of contents'
    assert all(link['heading'] for link in anchors['links']), anchors['links']
    if path.startswith('/vi/'):
        name = path.strip('/').replace('/', '-')
        await page.screenshot(path=f'/tmp/proxvn-guide-{name}-{width}.png')
    first_id = anchors['links'][0]['id']
    await page.locator('article.prose a[href^="#"]:not([href="#"])').first.click()
    await page.wait_for_function('(id) => decodeURIComponent(location.hash.slice(1)) === id', arg=first_id)
    target_position = await page.evaluate('(id) => document.getElementById(id).getBoundingClientRect().top', first_id)
    header_bottom = await page.locator('.site-header').evaluate('(e) => e.getBoundingClientRect().bottom')
    assert target_position >= header_bottom - 1, 'anchor heading is hidden by the site header'
    metrics = await overflow(page)
    assert metrics['width'] <= width, metrics
    overlaps = await page.locator('article.prose pre').evaluate_all("""blocks => blocks.flatMap((pre, index) => {
      const code = pre.querySelector('code'), button = pre.querySelector('.copy');
      if (!code || !button) return [];
      const range = document.createRange(); range.selectNodeContents(code);
      const b = button.getBoundingClientRect(), p = pre.getBoundingClientRect();
      const overlap = Array.from(range.getClientRects()).some(r =>
        r.width > 0 && r.height > 0 && r.left < b.right && r.right > b.left &&
        r.top < b.bottom && r.bottom > b.top && r.left < p.right && r.right > p.left);
      return overlap ? [{block: index, sample: code.textContent.slice(0, 70)}] : [];
    })""")
    assert not overlaps, {'copy_buttons_cover_code': overlaps}
    return {'viewport': width, 'sections': anchors['headings'], 'toc_links': len(anchors['links']), 'width': metrics['width']}

async def guide_language_switch(page, path):
    await page.goto(BASE + path, wait_until='networkidle')
    counterpart = path.removeprefix('/vi') if path.startswith('/vi/') else '/vi' + path
    button = page.locator('[data-lang-switch]')
    assert await button.get_attribute('href') == counterpart, 'language switch must keep the same article'
    await button.click()
    await page.wait_for_url(BASE + counterpart)
    assert await page.locator('html').get_attribute('lang') == ('en' if path.startswith('/vi/') else 'vi')
    assert await page.locator('article.prose h1').count() == 1
    assert await page.locator('[data-lang-switch]').get_attribute('href') == path
    await page.locator('[data-lang-switch]').click()
    await page.wait_for_url(BASE + path)
    return {'from': path, 'to': counterpart, 'round_trip': True}

async def guide_copy_commands(page, path):
    await page.goto(BASE + path, wait_until='networkidle')
    label = 'Sao chép' if path.startswith('/vi/') else 'Copy'
    copied_label = 'Đã chép' if path.startswith('/vi/') else 'Copied'
    labels = [text.strip() for text in await page.locator('article.prose .copy').all_text_contents()]
    assert labels and all(text == label for text in labels), {'expected_label': label, 'labels': labels}
    await page.evaluate("""() => {
      window.__qaCopied = []; window.__qaClipboardReject = false;
      Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {
        writeText: async text => {
          if (window.__qaClipboardReject) throw new Error('QA clipboard denied');
          window.__qaCopied.push({method: 'clipboard', text});
        }
      }});
      const original = document.execCommand.bind(document);
      document.execCommand = function (command, ...args) {
        if (command !== 'copy') return original(command, ...args);
        const input = Array.from(document.querySelectorAll('textarea[readonly]')).pop();
        if (!input) return false;
        window.__qaCopied.push({method: 'fallback', text: input.value});
        return true;
      };
    }""")
    assert await page.evaluate('window.isSecureContext'), 'loopback clipboard API fixture needs a secure context'
    blocks = page.locator('article.prose pre')
    index = await blocks.evaluate_all("""elements => elements.findIndex(e => {
      const code = e.querySelector('code');
      return code && code.textContent.trim().includes(String.fromCharCode(10));
    })""")
    assert index >= 0, 'guide needs an actual multiline code block'
    block = blocks.nth(index)
    expected_multiline = (await block.locator('code').text_content()).strip()
    button = block.locator('.copy')
    await button.click()
    await page.wait_for_function('window.__qaCopied.length === 1')
    assert await page.evaluate('window.__qaCopied[0]') == {'method': 'clipboard', 'text': expected_multiline}
    assert (await button.inner_text()).strip() == copied_label
    # A second real click exercises the application's rejected-clipboard fallback,
    # retaining comments, line breaks and shell continuations in the copied code.
    await page.wait_for_function('(button) => !button.disabled && button.textContent.trim() === ' + json.dumps(label), arg=await button.element_handle())
    await page.evaluate('window.__qaClipboardReject = true')
    await button.click()
    await page.wait_for_function('window.__qaCopied.length === 2')
    assert await page.evaluate('window.__qaCopied[1]') == {'method': 'fallback', 'text': expected_multiline}
    commands = page.locator('article.prose .cmd')
    command_count = await commands.count()
    if command_count:
        command = commands.first
        expected_command = (await command.locator('code').text_content()).strip()
        await page.evaluate('window.__qaClipboardReject = false')
        await command.locator('[data-copy]').click()
        await page.wait_for_function('window.__qaCopied.length === 3')
        assert await page.evaluate('window.__qaCopied[2]') == {'method': 'clipboard', 'text': expected_command}, 'copy must exclude prompt and button label'
    return {'language': 'vi' if path.startswith('/vi/') else 'en', 'multiline_lines': len(expected_multiline.splitlines()), 'clipboard_api': True, 'clipboard_fallback': True, 'prompt_excluded': bool(command_count)}

async def mobile_long_code_copy_toolbar(page):
    await page.set_viewport_size({'width': 375, 'height': 812})
    cases = []
    for path in ('/download', '/vi/download', '/docs/self-host', '/vi/docs/self-host'):
        await page.goto(BASE + path, wait_until='networkidle')
        blocks = page.locator('.prose pre')
        index = await blocks.evaluate_all("""elements => elements.reduce((best, pre, index) => {
          const code = pre.querySelector('code');
          if (!code || !pre.offsetHeight || pre.offsetHeight > 650) return best;
          const lines = code.textContent.trim().split(String.fromCharCode(10));
          const length = lines[lines.length - 1].length;
          return length > best.length ? {index, length} : best;
        }, {index: -1, length: 80}).index""")
        assert index >= 0, 'fixture needs a visible code block with a long final line: ' + path
        block = blocks.nth(index)
        await block.scroll_into_view_if_needed()
        await block.evaluate('(pre) => { pre.scrollLeft = 0; }')
        geometry = await block.evaluate("""pre => {
          const button = pre.querySelector('.copy'), code = pre.querySelector('code');
          const b = button.getBoundingClientRect(), p = pre.getBoundingClientRect();
          const range = document.createRange(); range.selectNodeContents(code);
          const firstLineTop = Math.min(...Array.from(range.getClientRects()).filter(r => r.width && r.height).map(r => r.top));
          return {left: b.left, right: b.right, top: b.top, bottom: b.bottom,
                  blockLeft: p.left, blockRight: p.right, firstLineTop, viewport: innerWidth};
        }""")
        assert geometry['left'] >= max(0, geometry['blockLeft']), geometry
        assert geometry['right'] <= min(geometry['viewport'], geometry['blockRight']), geometry
        assert geometry['top'] >= 0 and geometry['bottom'] <= 812, geometry
        assert geometry['bottom'] <= geometry['firstLineTop'] + 1, 'Copy must use the toolbar above code, not follow the final command: ' + str(geometry)
        expected = (await block.locator('code').text_content()).strip()
        await page.evaluate("""() => {
          window.__qaToolbarCopied = [];
          Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {
            writeText: async text => { window.__qaToolbarCopied.push(text); }
          }});
        }""")
        await block.locator('.copy').click()
        await page.wait_for_function('window.__qaToolbarCopied.length === 1')
        assert await page.evaluate('window.__qaToolbarCopied[0]') == expected, 'Copy must retain the entire long command and all line breaks'
        image_name = path.strip('/').replace('/', '-')
        await block.screenshot(path='/tmp/proxvn-copy-toolbar-' + image_name + '.png')
        cases.append({'path': path, 'copied_characters': len(expected), 'button_right': geometry['right'], 'viewport': 375})
    return {'cases': cases, 'toolbar_above_code': True, 'exact_multiline_copy': True}

async def main():
    async with async_playwright() as p:
        try: browser = await p.firefox.launch(headless=True)
        except Exception: browser = await p.chromium.launch(executable_path='/usr/bin/google-chrome', headless=True, args=['--no-sandbox'])
        context = await browser.new_context(viewport={'width': 1440, 'height': 1000}, locale='en-US', reduced_motion='reduce')
        REPORT['browser'] = {'engine': browser.browser_type.name, 'version': browser.version}
        await context.add_init_script("""window.WebSocket = class {constructor(){this.readyState=1;}close(){this.readyState=3;}send(){}};""")
        harness = Harness()
        await context.route('**/*', harness.route)
        page = await context.new_page()
        page.on('pageerror', lambda error: REPORT['js_errors'].append(str(error)))
        def console_message(message):
            if message.type != 'error': return
            # The suite intentionally exercises mocked HTTP503 and blocked ad scripts.
            bucket = 'expected_network_errors' if 'Failed to load resource' in message.text and ('503' in message.text or 'net::ERR_FAILED' in message.text) else 'console_errors'
            REPORT[bucket].append(message.text)
        page.on('console', console_message)

        # Public page controls and small-screen rendering.
        for path in ['/', '/vi/', '/docs/', '/vi/docs/', '/docs/console', '/vi/docs/console', '/blog/', '/vi/blog/', '/privacy', '/terms', '/download']:
            await page.set_viewport_size({'width': 375, 'height': 812})
            await page.goto(BASE + path, wait_until='networkidle')
            metrics = await overflow(page)
            (ok if metrics['width'] <= 375 else fail)('mobile public overflow ' + path, metrics)
            if path == '/download':
                await page.screenshot(path='/tmp/proxvn-install-mobile.png', full_page=True)
                await page.screenshot(path='/tmp/proxvn-install-mobile-viewport.png')
        await page.goto(BASE + '/', wait_until='networkidle')
        await page.locator('[data-menu]').click()
        assert await page.locator('[data-menu]').get_attribute('aria-expanded') == 'true'
        await page.keyboard.press('Escape')
        assert await page.locator('[data-menu]').get_attribute('aria-expanded') == 'false'
        await page.locator('[data-theme-toggle]').click()
        assert await page.locator('html').get_attribute('data-theme') in ['dark', 'light']
        await page.screenshot(path='/tmp/proxvn-home-mobile.png', full_page=True)
        await page.screenshot(path='/tmp/proxvn-home-mobile-viewport.png')
        ok('public mobile menu Escape and theme controls')

        for path in ('/', '/vi/'):
            await check('localized public availability and policy limits ' + path,
                        lambda path=path: public_status_and_limits(page, harness, path))

        await check('mobile long-code Copy toolbar visible and exact',
                    lambda: mobile_long_code_copy_toolbar(page))

        # New EN/VI articles remain fully offline, like the Console/ad fixtures.
        for path in GUIDE_PATHS:
            for width in (1440, 375):
                await check('guide layout and TOC ' + str(width) + ' ' + path,
                            lambda path=path, width=width: guide_layout_and_anchors(page, path, width))
            await check('guide same-article language switch ' + path,
                        lambda path=path: guide_language_switch(page, path))
            await check('guide localized exact command copy ' + path,
                        lambda path=path: guide_copy_commands(page, path))

        # Language-switch tests intentionally persist the reader's preference.
        # Isolate the existing English Console fixtures from that browser state.
        await page.evaluate("localStorage.setItem('pv-lang', 'en')")
        # Login is a real rendered form; every API operation is mocked.
        await page.goto(BASE + '/console/', wait_until='networkidle')
        assert await page.locator('.auth-card').is_visible()
        await page.locator('#u').fill('qaadmin')
        await page.locator('#p').fill('safe-qa-password')
        await page.locator('button[type=submit]').click()
        await page.wait_for_selector('#k1 .kpi')
        assert await page.evaluate("localStorage.getItem('pv-token')") == 'qa-mock-token'
        assert '2.0.0-qa' in await page.locator('#srv').inner_text()
        ok('admin login, local session persistence and live HTTP polling overview')
        harness.fail_profile_once = True
        await page.reload(wait_until='networkidle')
        await page.wait_for_selector('#retry-session')
        assert await page.evaluate("localStorage.getItem('pv-token')") == 'qa-mock-token'
        await page.locator('#retry-session').click()
        await page.wait_for_selector('#k1 .kpi')
        ok('transient profile error keeps the admin session and retry restores the view')

        # Users: pagination, filters, protected self-account, creation and actions.
        await page.goto(BASE + '/console/#/users', wait_until='networkidle')
        await page.wait_for_selector('#list tbody tr')
        assert await page.locator('#list tbody tr').count() == 25
        assert await page.locator('#list tr').filter(has_text='qaadmin').locator('[data-role],[data-del],[data-key]').count() == 0
        await page.locator('[data-page="1"]').click()
        assert await page.locator('#list tbody tr').count() == 8
        await page.locator('#q').fill('user00')
        assert await page.locator('#list tbody tr').count() == 1
        assert 'Page 1 / 1' in await page.locator('#user-pages').inner_text()
        await page.locator('#q').fill('')
        await page.locator('#user-role').select_option('admin')
        assert await page.locator('#list tbody tr').count() == 6
        await page.locator('#user-role').select_option('')
        await page.locator('#q').fill('user01')
        await page.locator('[data-role]').click()
        assert await page.locator('.modal-bg').is_visible()
        await page.locator('.modal [data-close]').click()
        assert not [x for x in harness.api_calls if x['path'].endswith('/role')]
        await page.locator('[data-role]').click()
        await page.locator('.modal [data-ok]').click()
        await page.wait_for_function("document.querySelector('#list tbody tr td:nth-child(3)').textContent.includes('admin')")
        await page.locator('[data-key]').click()
        await page.locator('.modal [data-ok]').click()
        await page.wait_for_selector('.modal code')
        assert await page.locator('.modal code').inner_text() == 'qa-new-mock-key'
        await page.keyboard.press('Escape')
        await page.locator('#add').click()
        await page.locator('#nu-name').fill('invalid name')
        assert not await page.locator('#nu-name').evaluate('(e)=>e.checkValidity()'), 'username pattern must reject spaces on modern browsers'
        await page.locator('#nu-name').fill('qa-created')
        assert await page.locator('#nu-name').evaluate('(e)=>e.checkValidity()'), 'username pattern must permit ordinary hyphens'
        await page.locator('#nu-email').fill('created@example.test')
        await page.locator('#nu-password').fill('another-safe-qa-pass')
        await page.locator('#nu [type=submit]').click()
        await page.wait_for_selector('.modal-bg', state='detached')
        await page.locator('#q').fill('qa-created')
        await page.wait_for_selector('#list tbody tr')
        assert await page.locator('#list tbody tr').count() == 1
        await page.locator('[data-del]').click()
        await page.locator('.modal [data-ok]').click()
        await page.wait_for_selector('#list .empty')
        ok('users pagination, search, role filter, self protection, confirm cancel, role change, key reset, create/delete')

        # Readiness, validation, save lifecycle and late edits.
        await page.goto(BASE + '/console/#/site', wait_until='networkidle')
        await page.wait_for_selector('#save-settings')
        assert await page.locator('#save-settings').is_disabled()
        assert await page.locator('#sf').get_attribute('data-dirty') == 'false'
        assert '66 URLs' in await page.locator('#server-readiness').inner_text()
        assert await page.locator('.public-checks a').count() == 5
        await page.locator('[name=ads_enabled]').check()
        await page.locator('[name=adsense_client]').fill('ca-pub-invalid')
        put_count = len([x for x in harness.api_calls if x['method'] == 'PUT'])
        await page.locator('#save-settings').click()
        assert not await page.locator('[name=adsense_client]').evaluate('(e)=>e.checkValidity()')
        assert len([x for x in harness.api_calls if x['method'] == 'PUT']) == put_count
        await page.locator('[name=adsense_client]').fill('ca-pub-1234567890123456')
        await page.locator('[name=slot_home_mid]').fill('not-numeric')
        await page.locator('#save-settings').click()
        assert not await page.locator('[name=slot_home_mid]').evaluate('(e)=>e.checkValidity()')
        await page.locator('[name=slot_home_mid]').fill('1234567890')
        await page.locator('[name=donate_url]').fill('javascript:alert(1)')
        await page.locator('#save-settings').click()
        assert not await page.locator('[name=donate_url]').evaluate('(e)=>e.checkValidity()')
        await page.locator('[name=donate_url]').fill('https://example.test/donate')
        assert 'Configured' in await page.locator('#readiness .readiness-item').first.inner_text()
        harness.hold_save = asyncio.Event()
        await page.locator('#save-settings').click()
        await harness.save_started.wait()
        assert await page.locator('#save-settings').is_disabled()
        assert 'Saving' in await page.locator('#save-status').inner_text()
        await page.locator('[name=contact_email]').fill('updated@example.test')
        harness.hold_save.set()
        await page.wait_for_function("document.querySelector('#save-status').textContent.includes('Unsaved')")
        assert await page.locator('#sf').get_attribute('data-dirty') == 'true'
        harness.hold_save = None
        await page.locator('#save-settings').click()
        await page.wait_for_function("document.querySelector('#sf').dataset.dirty==='false'")
        assert harness.settings['contact_email'] == 'updated@example.test'
        assert await page.locator('#save-settings').is_disabled()
        ok('site readiness, publisher/slot/URL validation, saving disabled, concurrent edits remain dirty, final save cleans state')
        await page.locator('[name=sp_active]').check()
        await page.locator('#save-settings').click()
        assert not await page.locator('[name=sp_text]').evaluate('(e)=>e.checkValidity()')
        await page.locator('[name=sp_active]').uncheck()
        await page.locator('[name=contact_email]').fill('sponsor-recovery@example.test')
        await page.locator('#save-settings').click()
        await page.wait_for_function("document.querySelector('#sf').dataset.dirty==='false'")
        assert harness.settings['sponsor']['active'] is False
        ok('sponsor invalid state recovers after disabling the sponsor')
        harness.fail_save = True
        await page.locator('[name=contact_email]').fill('unsaved@example.test')
        await page.locator('#save-settings').click()
        await page.wait_for_function("document.querySelector('#settings-error').textContent.includes('QA save')")
        assert await page.locator('#sf').get_attribute('data-dirty') == 'true'
        assert await page.locator('#save-settings').is_enabled()
        harness.fail_save = False
        await page.locator('#save-settings').click()
        await page.wait_for_function("document.querySelector('#sf').dataset.dirty==='false'")
        await page.locator('#inow').click()
        await page.wait_for_function("Array.from(document.querySelectorAll('.toast')).some(e=>e.textContent.includes('66'))")
        await page.locator('#mail-test').click()
        await page.wait_for_function("Array.from(document.querySelectorAll('.toast')).some(e=>e.textContent.includes('qa@example.test'))")
        ok('site failed-save recovery, mocked IndexNow and test email actions')
        harness.fail_settings_once = True
        await page.reload(wait_until='networkidle')
        await page.wait_for_selector('#retry-settings')
        await page.locator('#retry-settings').click()
        await page.wait_for_selector('#save-settings')
        ok('settings load error provides a working retry')

        # Connection migration configuration: validation is local, the save body
        # excludes read-only metadata, and a failed save retains pending edits.
        await page.goto(BASE + '/console/#/connection', wait_until='networkidle')
        await page.wait_for_selector('#save-connection')
        assert await page.locator('#save-connection').is_disabled()
        assert await page.locator('#connection-form').get_attribute('data-dirty') == 'false'
        connection_puts = len([x for x in harness.api_calls if x['path'] == '/api/admin/connection-settings' and x['method'] == 'PUT'])
        await page.locator('[name=tunnel_host]').fill('https://bad.example.test/path')
        await page.locator('[name=tunnel_port]').fill('65536')
        await page.locator('[name=next_cert_pin]').fill('not-a-fingerprint')
        await page.locator('#save-connection').click()
        assert await page.locator('#connection-errors').is_visible()
        assert await page.locator('#connection-errors').evaluate('(e)=>e===document.activeElement')
        assert await page.locator('#connection-errors a').count() == 3
        assert len([x for x in harness.api_calls if x['path'] == '/api/admin/connection-settings' and x['method'] == 'PUT']) == connection_puts
        ok('connection settings reject invalid host, port and certificate pin without an API write')
        await page.locator('[name=tunnel_host]').fill('next.example.test')
        await page.locator('[name=tunnel_port]').fill('9443')
        await page.locator('[name=next_cert_pin]').fill('b' * 64)
        await page.locator('#save-connection').click()
        await page.wait_for_function("document.querySelector('#connection-form').dataset.dirty==='false'")
        assert harness.connection['tunnel_host'] == 'next.example.test'
        assert harness.connection['tunnel_port'] == 9443
        assert harness.connection['next_cert_pin'] == 'b' * 64
        assert await page.locator('#save-connection').is_disabled()
        ok('connection settings save only writable fields and update the clean state')
        harness.fail_connection_save = True
        await page.locator('[name=public_host]').fill('migration.example.test')
        await page.locator('#save-connection').click()
        await page.wait_for_function("document.querySelector('#connection-errors').textContent.includes('QA connection')")
        assert await page.locator('[name=public_host]').input_value() == 'migration.example.test'
        assert await page.locator('#connection-form').get_attribute('data-dirty') == 'true'
        assert await page.locator('#save-connection').is_enabled()
        harness.fail_connection_save = False
        await page.locator('#save-connection').click()
        await page.wait_for_function("document.querySelector('#connection-form').dataset.dirty==='false'")
        ok('connection failed save retains values and retry succeeds')

        # Personal profile: all writes stay scoped to the signed-in account,
        # avatar requests use the authenticated fetch path, and export is a
        # private download.  The selectors are stable IDs from the account UI.
        await page.goto(BASE + '/console/#/account', wait_until='networkidle')
        await page.wait_for_selector('#profile-name-form')
        assert await page.locator('#display-name').count() == 1
        assert await page.locator('#profile-avatar').count() == 1
        assert await page.locator('#profile-name-form').is_visible()
        await page.locator('#display-name').fill('QA Display Name')
        await page.locator('#profile-name-form [type=submit]').click()
        await page.wait_for_function("document.querySelector('#profile-status')?.textContent.includes('QA') || document.querySelector('#display-name')?.value === 'QA Display Name'")
        assert harness.profile['display_name'] == 'QA Display Name'
        harness.fail_display_name_once = True
        await page.locator('#display-name').fill('Retained after failure')
        await page.locator('#profile-name-form [type=submit]').click()
        await page.wait_for_function("document.querySelector('#profile-status')?.textContent.length > 0")
        assert await page.locator('#display-name').input_value() == 'Retained after failure', 'failed display-name save must retain the edit'
        assert harness.profile['display_name'] == 'QA Display Name'
        await page.locator('#profile-name-form [type=submit]').click()
        await page.wait_for_function("document.querySelector('#profile-status')?.textContent.includes('Retained') || document.querySelector('#display-name')?.value === 'Retained after failure'")
        assert harness.profile['display_name'] == 'Retained after failure'

        # Client-side MIME and size checks should prevent invalid uploads from
        # reaching the API.  A valid upload is then fetched as a private blob.
        avatar_posts = lambda: len([x for x in harness.api_calls if x['path'] == '/api/profile/avatar' and x['method'] == 'POST'])
        before_avatar = avatar_posts()
        await page.locator('#avatar-input').set_input_files({'name': 'bad.gif', 'mimeType': 'image/gif', 'buffer': b'GIF89a QA'})
        await page.locator('#avatar-upload').click()
        await page.wait_for_timeout(100)
        assert avatar_posts() == before_avatar, 'invalid avatar MIME must be rejected before upload'
        await page.locator('#avatar-input').set_input_files({'name': 'too-large.jpg', 'mimeType': 'image/jpeg', 'buffer': b'0' * (2 * 1024 * 1024 + 1)})
        await page.locator('#avatar-upload').click()
        await page.wait_for_timeout(100)
        assert avatar_posts() == before_avatar, 'oversized avatar must be rejected before upload'
        await page.locator('#avatar-input').set_input_files({'name': 'avatar.jpg', 'mimeType': 'image/jpeg', 'buffer': b'\xff\xd8\xff\xe0QA\xff\xd9'})
        await page.locator('#avatar-upload').click()
        await page.wait_for_function("document.querySelector('#profile-avatar')?.getAttribute('src')?.startsWith('blob:') || document.querySelector('#profile-avatar')?.getAttribute('data-avatar') === 'loaded'")
        assert avatar_posts() == before_avatar + 1
        assert harness.profile['avatar'] is True
        assert len([x for x in harness.api_calls if x['path'] == '/api/profile/avatar' and x['method'] == 'GET']) >= 1
        assert not (await page.locator('#profile-avatar').get_attribute('src') or '').startswith('/api/profile/avatar'), 'private avatar must be loaded through authenticated fetch/blob URL'
        await page.locator('#avatar-remove').click()
        await page.wait_for_function("document.querySelector('#avatar-remove')?.disabled || !document.querySelector('#profile-avatar')?.getAttribute('src')")
        assert not harness.profile['avatar']
        assert len([x for x in harness.api_calls if x['path'] == '/api/profile/avatar' and x['method'] == 'DELETE']) == 1

        # Email changes remain pending until explicitly confirmed; cancellation
        # must clear only the pending request and leave the current email intact.
        email_form = page.locator('#email-change-form')
        await email_form.locator('input[type=email]').fill('new-qa@example.test')
        await email_form.locator('input[type=password]').fill('safe-qa-password')
        await email_form.locator('[type=submit]').click()
        await page.wait_for_function("document.querySelector('#pending-email')?.textContent.includes('new-qa@example.test')")
        assert harness.profile['pending_email'] == 'new-qa@example.test'
        await page.locator('#cancel-email-change').click()
        await page.wait_for_function("!document.querySelector('#pending-email') || !document.querySelector('#pending-email').textContent.includes('new-qa@example.test')")
        assert harness.profile['pending_email'] is None

        # Language and marketing preferences are one explicit JSON write.
        prefs = page.locator('#profile-preferences')
        await prefs.locator('#pref-language').select_option('vi')
        await prefs.locator('#pref-marketing').check()
        await prefs.locator('[type=submit]').click()
        await page.wait_for_function("document.querySelector('#profile-status')?.textContent.length > 0")
        assert harness.profile['lang'] == 'vi' and harness.profile['marketing_opt_in'] is True
        export_calls = len([x for x in harness.api_calls if x['path'] == '/api/profile/export'])
        async with page.expect_download() as download_info:
            await page.locator('#profile-export').click()
        download = await download_info.value
        assert download.suggested_filename.endswith('.json')
        assert len([x for x in harness.api_calls if x['path'] == '/api/profile/export']) == export_calls + 1
        ok('profile display-name save/failure retention, private avatar upload/remove, pending email cancellation, preferences and export')

        for view in ['system','all','users','security','connection','site','tunnels','subdomains','account']:
            await page.set_viewport_size({'width': 375, 'height': 812})
            await page.goto(BASE + '/console/#/' + view, wait_until='networkidle')
            await page.wait_for_selector('.content')
            if view == 'subdomains':
                await page.locator('[name=subdomain]').fill('bad/name')
                assert not await page.locator('[name=subdomain]').evaluate('(e)=>e.checkValidity()')
                await page.locator('[name=subdomain]').fill('qa-name')
                assert await page.locator('[name=subdomain]').evaluate('(e)=>e.checkValidity()')
            metrics = await overflow(page)
            (ok if metrics['width'] <= 375 else fail)('mobile console overflow ' + view, metrics)
        await page.goto(BASE + '/console/#/site', wait_until='networkidle')
        await page.wait_for_selector('#save-settings')
        await page.screenshot(path='/tmp/proxvn-admin-mobile.png', full_page=True)
        await page.evaluate('window.scrollTo(0,0)')
        await page.wait_for_timeout(2500)
        await page.screenshot(path='/tmp/proxvn-admin-mobile-viewport.png')
        await page.locator('[data-act=menu]').click()
        assert await page.locator('[data-act=menu]').get_attribute('aria-expanded') == 'true'
        await page.keyboard.press('Escape')
        assert await page.locator('[data-act=menu]').get_attribute('aria-expanded') == 'false'
        ok('admin mobile drawer, Escape and ARIA state')
        await page.set_viewport_size({'width': 1440, 'height': 1000})
        await page.screenshot(path='/tmp/proxvn-admin-desktop.png', full_page=True)
        await page.screenshot(path='/tmp/proxvn-admin-desktop-viewport.png')

        # The admin and account screenshots use synthetic values only. The
        # published images are generated from the shipped UI in both themes.
        update_screenshots = '--update-screenshots' in sys.argv
        if update_screenshots:
            from PIL import Image
        async def capture_console(view, name, width=1440, height=1000, theme='light', docs=False):
            await page.set_viewport_size({'width': width, 'height': height})
            await page.goto(BASE + '/console/#/' + view, wait_until='networkidle')
            await page.wait_for_selector('.content')
            await page.evaluate('(theme)=>{document.documentElement.dataset.theme=theme;localStorage.setItem("pv-theme",theme);scrollTo(0,0)}', theme)
            # Repaint native charts with the chosen theme tokens.
            await page.evaluate('dispatchEvent(new Event("resize"))')
            await page.wait_for_timeout(100)
            image_path = pathlib.Path('/tmp/proxvn-console-' + name + '.png')
            await page.screenshot(path=str(image_path))
            if update_screenshots:
                Image.open(image_path).save(ROOT / 'assets' / 'img' / 'screens' / ('console-' + name + '.webp'), 'WEBP', quality=86, method=6)
                if docs: Image.open(image_path).save(PROJECT / 'docs' / 'images' / ('console-' + name + '.png'))
        for theme in ('light', 'dark'):
            await page.set_viewport_size({'width': 375, 'height': 812})
            await page.goto(BASE + '/console/#/connection', wait_until='networkidle')
            await page.wait_for_selector('#save-connection')
            await page.evaluate('(theme)=>document.documentElement.dataset.theme=theme', theme)
            assert (await overflow(page))['width'] <= 375
            await page.locator('[data-act=menu]').click()
            assert await page.locator('.side-close').is_visible()
            await page.locator('[data-act=close-menu]').click()
            assert await page.locator('[data-act=menu]').get_attribute('aria-expanded') == 'false'
            assert await page.locator('[data-act=menu]').evaluate('(e)=>e===document.activeElement')
            await page.screenshot(path='/tmp/proxvn-console-connection-mobile-' + theme + '.png')
        await capture_console('system', 'system', docs=True)
        await capture_console('all', 'tunnels', docs=True)
        await capture_console('tunnels', 'mine', docs=True)
        await capture_console('site', 'site')
        await capture_console('connection', 'connection', theme='dark')
        await capture_console('tunnels', 'mobile', width=375, height=812, theme='dark')
        ok('Console light/dark preview screenshots and mobile drawer keyboard focus verified', {'documentation_images_updated': update_screenshots})

        harness.role = 'user'
        before_user = len(harness.api_calls)
        await page.goto(BASE + '/console/?fixture=user#/connection', wait_until='networkidle')
        await page.wait_for_selector('#limits .kpi')
        assert await page.locator('.side a[href="#/connection"]').count() == 0
        assert await page.locator('#connection-form').count() == 0
        assert not [call for call in harness.api_calls[before_user:] if call['path'].startswith('/api/admin/')], 'normal accounts must not request admin settings'
        await page.goto(BASE + '/console/?fixture=user#/account', wait_until='networkidle')
        await page.wait_for_selector('#profile-name-form')
        assert await page.locator('#display-name').count() == 1
        assert await page.locator('#email-change-form').count() == 1
        assert not [call for call in harness.api_calls[before_user:] if call['path'].startswith('/api/admin/')], 'normal account profile must not request admin APIs'
        ok('normal account can use private profile while connection administration stays hidden and no admin APIs are requested')
        harness.role = 'admin'

        # Public ad lifecycle with a new context/page per configuration to avoid stale slots.
        async def ad_case(name, public, mode, expected):
            harness.public = copy.deepcopy(public)
            harness.ad_mode = mode
            before = len(harness.ad_calls)
            await page.goto(BASE + '/', wait_until='networkidle')
            await page.wait_for_timeout(150)
            await expected(before)
            ok(name)

        async def no_ads(before):
            assert len(harness.ad_calls) == before, 'unexpected publisher script request'
            assert await page.locator('ins.adsbygoogle').count() == 0
            assert await page.locator('.ad-slot.on').count() == 0
        for cfg in [
            {'ads': {'client':'ca-pub-invalid','slots': {'home_mid':'123'}}},
            {'ads': {'client':'ca-pub-1234567890123456','slots': {}}},
            {'ads': {'client':'ca-pub-1234567890123456','slots': {'home_mid':'x'}}},
        ]:
            await ad_case('ads invalid publisher/empty or invalid slots do not request script ' + json.dumps(cfg), cfg, 'filled', no_ads)

        good_ads = {'ads': {'client': 'ca-pub-1234567890123456', 'slots': {'home_mid':'1234567890'}}}
        async def lazy_filled(before):
            slot = page.locator('[data-ad=home_mid]')
            box = await slot.bounding_box()
            assert box is not None
            assert len(harness.ad_calls) == before, 'publisher script should stay lazy before near viewport'
            await slot.scroll_into_view_if_needed()
            await page.wait_for_function("document.querySelector('ins.adsbygoogle')?.getAttribute('data-ad-status') === 'filled'")
            assert len(harness.ad_calls) == before + 1
            assert await slot.is_visible()
            assert await page.locator('ins.adsbygoogle').get_attribute('data-ad-slot') == '1234567890'
        await ad_case('ads valid config loads lazily near viewport and receives filled status', good_ads, 'filled', lazy_filled)
        async def hidden_after_request(before):
            slot = page.locator('[data-ad=home_mid]')
            await slot.scroll_into_view_if_needed()
            await page.wait_for_function("document.querySelector('[data-ad=home_mid]').classList.contains('empty')")
            assert len(harness.ad_calls) == before + 1
            assert not await slot.is_visible()
            assert await slot.evaluate('(e)=>e.getBoundingClientRect().height') >= 280, 'empty ads retain reserved geometry to avoid layout shift'
        await ad_case('ads unfilled response hides content and retains reserved geometry', good_ads, 'unfilled', hidden_after_request)
        await ad_case('ads script failure hides content and retains reserved geometry', good_ads, 'scriptfail', hidden_after_request)
        await browser.close()

if __name__ == '__main__':
    try:
        asyncio.run(main())
    except Exception as exc:
        fail('QA harness stopped unexpectedly', traceback.format_exc())
    print(json.dumps(REPORT, ensure_ascii=False, indent=2))
    raise SystemExit(bool(REPORT['failed'] or REPORT['js_errors'] or REPORT['console_errors'] or REPORT['requests']))
