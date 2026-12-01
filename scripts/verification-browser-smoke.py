#!/usr/bin/env python3
"""Exercise email-verification UI against offline browser fixtures only.

Run: python3 scripts/verification-browser-smoke.py
No real accounts, credentials, mail or production requests are used.
"""
import asyncio
import importlib.util
import json
import pathlib
from urllib.parse import urlparse

from playwright.async_api import async_playwright

spec = importlib.util.spec_from_file_location('browser_smoke', pathlib.Path(__file__).with_name('browser-smoke.py'))
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)


class VerificationHarness(base.Harness):
    def __init__(self):
        super().__init__()
        self.verified = False
        self.required = True
        self.available = True
        self.resends = 0
        self.summaries = 0

    async def route(self, route):
        req = route.request
        path = urlparse(req.url).path
        payload = None
        status = 200
        if path == '/api/auth/login':
            status = 403
            payload = {'success': False, 'error': 'Fixture backend message', 'code': 'email_not_verified'}
        elif path == '/api/auth/register':
            payload = {'success': True, 'data': {'verification_required': True}}
        elif path in ['/api/auth/resend-verification', '/api/profile/resend-verification']:
            self.resends += 1
            payload = {'success': True, 'data': 'generic fixture acknowledgement'}
        elif path == '/api/profile':
            blocked = self.required and not self.verified
            payload = {'success': True, 'data': {
                'username': 'pending-user', 'email': 'pending@example.test', 'role': 'user',
                'email_verified': self.verified, 'email_verification_required': self.required,
                'email_verification_blocked': blocked, 'verification_email_available': self.available,
                'api_key': '' if blocked else 'fixture-private-account-key'
            }}
        elif path == '/api/me/summary':
            self.summaries += 1
        if payload is not None:
            return await route.fulfill(status=status, content_type='application/json', body=json.dumps(payload))
        return await super().route(route)


async def main():
    results = []
    async with async_playwright() as p:
        try:
            browser = await p.firefox.launch(headless=True)
        except Exception:
            browser = await p.chromium.launch(executable_path='/usr/bin/google-chrome', headless=True, args=['--no-sandbox'])
        for lang in ['en', 'vi']:
            context = await browser.new_context(viewport={'width': 375, 'height': 812}, locale=lang)
            await context.add_init_script("""const realNow = Date.now; window.__qaOffset = 0; Date.now = () => realNow() + window.__qaOffset;
                localStorage.setItem('pv-lang', %s);
                window.WebSocket = class {constructor(){this.readyState=1;}close(){}send(){}};""" % json.dumps(lang))
            h = VerificationHarness()
            await context.route('**/*', h.route)
            page = await context.new_page()
            errors = []
            page.on('pageerror', lambda error: errors.append(str(error)))
            await page.goto(base.BASE + '/console/', wait_until='networkidle')
            await page.locator('#resend-verification').click()
            assert await page.locator('#u').evaluate('(el) => el === document.activeElement')
            assert h.resends == 0
            await page.locator('#u').fill('pending@example.test')
            await page.locator('#p').fill('fixture-password')
            await page.locator('button[type=submit]').click()
            await page.wait_for_function("document.getElementById('err').textContent.length > 0 && !document.querySelector('button[type=submit]').disabled")
            assert 'Fixture backend message' not in await page.locator('#err').inner_text()
            await page.locator('#resend-verification').click()
            await page.wait_for_function("document.getElementById('resend-status').textContent.length > 0")
            assert h.resends == 1 and await page.locator('#resend-verification').is_disabled()
            assert '60' in await page.locator('#resend-status').inner_text()
            assert await page.locator('#u').get_attribute('maxlength') == '254'
            await page.locator('[data-act=lang]').click()
            assert await page.locator('#resend-verification').is_disabled()
            await page.reload(wait_until='networkidle')
            assert await page.locator('#resend-verification').is_disabled()
            assert not await page.evaluate("JSON.stringify(localStorage).includes('pending@example.test')")
            results.append(lang + ': login recovery, generic message, shared cooldown, reload/language persistence')

            await page.evaluate("localStorage.removeItem('pv-verification-until')")
            await page.goto(base.BASE + '/console/#/register', wait_until='networkidle')
            await page.locator('#u').fill('new-fixture-user')
            await page.locator('#e').fill('new-fixture@example.test')
            await page.locator('#p').fill('fixture-password')
            await page.locator('button[type=submit]').click()
            await page.wait_for_selector('#verification-actions:not([hidden])')
            assert 'new-fixture@example.test' in await page.locator('#err').inner_text()
            assert await page.locator('#u').is_disabled()
            assert await page.locator('#resend-verification').is_disabled()
            await page.evaluate('window.__qaOffset += 61000')
            await page.wait_for_function("!document.getElementById('resend-verification').disabled")
            await page.locator('#resend-verification').click()
            await page.wait_for_function("document.getElementById('resend-status').textContent.length > 0")
            assert h.resends == 2
            results.append(lang + ': registration confirmation, email, resend countdown and expiry')

            await page.evaluate("localStorage.setItem('pv-token','fixture-existing-session'); localStorage.removeItem('pv-verification-until')")
            await page.goto(base.BASE + '/console/#/subdomains', wait_until='networkidle')
            await page.reload(wait_until='networkidle')
            await page.wait_for_selector('#account-verification:not([hidden])')
            assert page.url.endswith('#/account')
            assert await page.locator('#key-panel').is_hidden()
            assert await page.locator('#quick-panel').is_hidden()
            assert await page.locator('.side a[href="#/subdomains"]').count() == 0
            assert h.summaries == 0
            assert await page.locator('#account-resend').is_enabled()
            await page.locator('#account-resend').click()
            await page.wait_for_function("document.getElementById('verification-status').textContent.length > 0")
            assert h.resends == 3 and await page.locator('#account-resend').is_disabled()
            for width in [375, 1440]:
                await page.set_viewport_size({'width': width, 'height': 900})
                metrics = await base.overflow(page)
                assert metrics['width'] <= width, metrics
                boxes = await page.locator('#account-verification .toolbar button').evaluate_all('(items) => items.map(el => ({x:el.getBoundingClientRect().x,y:el.getBoundingClientRect().y,w:el.getBoundingClientRect().width,h:el.getBoundingClientRect().height}))')
                a, b = boxes
                assert a['x'] + a['w'] <= b['x'] + 1 or b['x'] + b['w'] <= a['x'] + 1 or a['y'] + a['h'] <= b['y'] + 1 or b['y'] + b['h'] <= a['y'] + 1
                layout = await page.evaluate('''() => {
                    const rect = el => { const r=el.getBoundingClientRect(); return {x:r.x,y:r.y,w:r.width,h:r.height}; };
                    return {profile:rect(document.getElementById('prof').closest('.panel')),
                        password:rect(document.getElementById('pw').closest('.panel')),
                        keyWrapperDisplay:getComputedStyle(document.getElementById('key-panel').parentElement).display};
                }''')
                assert layout['keyWrapperDisplay'] == 'none', layout
                assert abs(layout['password']['x'] - layout['profile']['x']) <= 1, layout
                assert abs(layout['password']['w'] - layout['profile']['w']) <= 1, layout
                assert layout['password']['y'] >= layout['profile']['y'] + layout['profile']['h'] - 1, layout
                await page.screenshot(path='/tmp/proxvn-verification-' + lang + '-' + str(width) + '.png', full_page=True)
            await page.screenshot(path='/tmp/proxvn-verification-' + lang + '.png', full_page=True)
            results.append(lang + ': restricted account, hidden key/reservations, resend, mobile/desktop button layout')

            h.verified = True
            await page.locator('#verification-refresh').click()
            await page.wait_for_selector('.verification-state.verified')
            assert await page.locator('#account-verification').is_hidden()
            assert await page.locator('#key-panel').is_visible()
            assert await page.locator('.side a[href="#/subdomains"]').count() == 1
            assert h.summaries > 0
            assert await page.locator('#key-panel').evaluate('(el) => getComputedStyle(el.parentElement).display') == 'grid'
            results.append(lang + ': refreshed verification restores account features without signing in again')

            h.verified = False
            h.required = False
            await page.reload(wait_until='networkidle')
            await page.wait_for_selector('#account-verification:not([hidden])')
            assert await page.locator('#key-panel').is_visible()
            assert await page.locator('#account-resend').is_disabled()  # shared cooldown survives reload
            h.available = False
            await page.locator('#verification-refresh').click()
            await page.wait_for_function("document.getElementById('account-resend').dataset.unavailable === 'true'")
            assert await page.locator('#account-resend').is_disabled()
            assert await page.locator('#verification-refresh').is_enabled()
            assert not errors, errors
            results.append(lang + ': optional verification preserves features; mail outage disables resend but keeps refresh')
            await context.close()
        await browser.close()
    assert not base.REPORT['requests'], base.REPORT['requests']
    print(json.dumps({'passed': results, 'count': len(results), 'network': 'offline fixtures only'}, ensure_ascii=False, indent=2))


if __name__ == '__main__':
    asyncio.run(main())
