#!/usr/bin/env python3
"""Exercise the Posts console against isolated in-memory API fixtures.

Requires Python Playwright and /usr/bin/google-chrome. No real server, account,
email, crawler submission or database is used. Screenshots stay under /tmp.
"""
import asyncio
import copy
import importlib.util
import json
from pathlib import Path
from urllib.parse import urlparse, unquote

from playwright.async_api import async_playwright

spec = importlib.util.spec_from_file_location('console_smoke', Path(__file__).with_name('browser-smoke.py'))
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)

SEED = {
    'id': 'seed-en', 'language': 'en', 'slug': 'existing-article',
    'title': 'Existing <img src=x onerror=alert(1)> article',
    'description': 'An existing imported HTML article.', 'author': 'ProxVN',
    'content': '<h2>Existing source</h2><p>Keep this HTML editable.</p>',
    'format': 'html', 'status': 'published', 'created_at': '2026-11-01T09:00:00Z',
    'updated_at': '2026-12-01T09:00:00Z', 'published_at': '2026-11-01T09:00:00Z',
}


class PostsHarness(base.Harness):
    def __init__(self):
        super().__init__()
        self.posts = [copy.deepcopy(SEED), {**copy.deepcopy(SEED), 'id': 'seed-vi', 'language': 'vi', 'slug': 'bai-viet-tieng-viet', 'title': 'Bài viết tiếng Việt', 'format': 'markdown', 'status': 'draft'}]
        self.fail_next = False
        self.conflict_next = False

    async def route(self, route):
        request = route.request
        path = unquote(urlparse(request.url).path)
        if not path.startswith('/api/admin/posts'):
            return await super().route(route)
        data = request.post_data_json if request.post_data else None
        self.api_calls.append({'method': request.method, 'path': path, 'body': data})
        async def respond(value, status=200):
            return await route.fulfill(status=status, content_type='application/json', body=json.dumps(value))
        if request.method in ('POST', 'PUT'):
            assert set(data) == {'language', 'slug', 'title', 'description', 'author', 'content', 'format', 'status'}
        if path == '/api/admin/posts/preview':
            return await respond({'html': '<h2>Rendered preview</h2><p>Current article body.</p><a href="https://example.test">Safe link</a>'})
        if path == '/api/admin/posts' and request.method == 'GET':
            return await respond({'posts': self.posts})
        if request.method in ('POST', 'PUT') and self.fail_next:
            self.fail_next = False
            return await respond({'error': 'QA save temporarily unavailable'}, 503)
        if request.method in ('POST', 'PUT') and self.conflict_next:
            self.conflict_next = False
            return await respond({'error': 'This URL is already in use'}, 409)
        if path == '/api/admin/posts' and request.method == 'POST':
            post = {**data, 'id': 'new-post', 'created_at': '2026-12-01T10:00:00Z', 'updated_at': '2026-12-01T10:00:00Z', 'published_at': None}
            self.posts.insert(0, post)
            return await respond(post, 201)
        post = next((post for post in self.posts if post['id'] == path.rsplit('/', 1)[-1]), None)
        if not post:
            return await respond({'error': 'Article not found'}, 404)
        if request.method == 'GET':
            return await respond(post)
        if request.method == 'PUT':
            post.update(data)
            return await respond(post)
        if request.method == 'DELETE':
            self.posts.remove(post)
            return await respond({'success': True})
        raise AssertionError('Unhandled post API request: ' + request.method + ' ' + path)


async def assert_fits(page, label):
    dimensions = await base.overflow(page)
    assert dimensions['width'] <= dimensions['viewport'], (label, dimensions)
    sizes = await page.locator('#view button:visible, #view .btn:visible, #view input:visible, #view select:visible, #view textarea:visible').evaluate_all('(els) => els.map(el => ({id:el.id, height:el.getBoundingClientRect().height})).filter(el => el.height < 43.5)')
    assert not sizes, (label, sizes)


async def exercise(browser, width, language):
    harness = PostsHarness()
    context = await browser.new_context(viewport={'width': width, 'height': 900}, reduced_motion='reduce')
    await context.route('**/*', harness.route)
    await context.add_init_script("if (window.top === window) { localStorage.setItem('pv-token','mock-posts-token');localStorage.setItem('pv-lang', '" + language + "'); }")
    page = await context.new_page()
    errors = []
    page.on('pageerror', lambda error: errors.append(str(error)))
    await page.goto(base.BASE + '/console/#/posts', wait_until='networkidle')
    await page.locator('.post-list-item').first.wait_for()
    assert await page.locator('.post-list-item').count() == 2
    assert await page.locator('.post-list-main img').count() == 0, 'metadata must render as text'
    assert await page.locator('.side a[href="#/posts"]').get_attribute('aria-current') == 'page'
    await assert_fits(page, 'list')
    await page.locator('#posts-language').select_option('vi')
    assert await page.locator('.post-list-item').count() == 1
    await page.locator('#posts-status').select_option('published')
    assert await page.locator('.post-list-item').count() == 0
    await page.locator('#posts-language').select_option('')
    assert await page.locator('.post-list-item').count() == 1
    await page.locator('#posts-search').fill('not-found')
    assert await page.locator('.post-list-item').count() == 0
    await page.locator('#posts-search').fill('')
    await page.locator('#posts-status').select_option('')
    await page.locator('a[href="#/posts?edit=seed-en"]').first.click()
    await page.locator('#post-format').wait_for()
    assert await page.locator('#post-format').input_value() == 'html'
    assert 'HTML' in await page.locator('#post-format-hint').inner_text()
    assert await page.locator('#post-content').input_value() == SEED['content']
    await page.locator('.post-back').click()
    await page.locator('a[href="#/posts?new=1"]').click()
    await page.locator('#post-save').click()
    assert await page.locator('#post-errors:focus').count() == 1
    assert await page.locator('#post-title').get_attribute('aria-invalid') == 'true'
    await page.locator('#post-errors a[href="#post-title"]').click()
    assert await page.locator('#post-title:focus').count() == 1
    assert await page.locator('.modal').count() == 0
    await page.locator('#post-title').fill('Đường dẫn và bài viết mới')
    assert await page.locator('#post-slug').input_value() == 'duong-dan-va-bai-viet-moi'
    await page.locator('#post-description').fill('Useful article summary for people and crawlers.')
    await page.locator('#post-content').fill('# Useful guide\n\nArticle body with [a link](https://example.test).')
    assert await page.locator('#post-title').get_attribute('aria-invalid') is None
    assert await page.locator('#post-errors').is_hidden()
    assert await page.locator('#post-form').get_attribute('data-dirty') == 'true'
    await page.locator('.post-back').click()
    await page.locator('.modal [data-close]').click()
    assert await page.locator('#post-title').input_value() == 'Đường dẫn và bài viết mới'
    await page.evaluate("location.hash = '#/posts'")
    await page.locator('.modal [data-close]').click()
    assert '?new=1' in page.url, 'manual hash changes must preserve the dirty editor'
    await page.locator('#post-preview-button').click()
    await page.locator('.post-preview-frame').wait_for()
    assert await page.locator('.post-preview-frame').get_attribute('sandbox') == ''
    assert 'default-src' in await page.locator('.post-preview-frame').get_attribute('srcdoc')
    assert await page.frame_locator('.post-preview-frame').locator('h2').inner_text() == 'Rendered preview'
    await assert_fits(page, 'editor preview')
    await page.evaluate('window.scrollTo(0, 0)')
    await page.screenshot(path='/tmp/proxvn-posts-editor-' + str(width) + '-' + language + '.png', full_page=True)
    await page.locator('#post-save-draft').click()
    await page.wait_for_url('**/#/posts?edit=new-post')
    await page.wait_for_function("document.querySelector('#post-save-status')?.textContent.length > 0 && document.querySelector('#post-form')?.dataset.dirty === 'false'")
    assert harness.posts[0]['status'] == 'draft'
    assert await page.locator('#post-public-url a').count() == 0, 'draft must have no public View link'
    await page.locator('#post-title').fill('Retained edits after server failure')
    harness.fail_next = True
    await page.locator('#post-save-draft').click()
    await page.locator('#post-errors:visible').wait_for()
    assert await page.locator('#post-title').input_value() == 'Retained edits after server failure'
    assert await page.locator('#post-form').get_attribute('data-dirty') == 'true'
    assert await page.locator('#post-errors:focus').count() == 1
    harness.conflict_next = True
    await page.locator('#post-save-draft').click()
    await page.wait_for_function("document.querySelector('#post-slug')?.getAttribute('aria-invalid') === 'true'")
    await page.locator('#post-save-draft').click()
    await page.wait_for_function("document.querySelector('#post-form')?.dataset.dirty === 'false'")
    await page.locator('#post-save').click()
    await page.locator('#post-unpublish').wait_for()
    assert harness.posts[0]['status'] == 'published'
    assert await page.locator('#post-public-url a').count() == 1
    await page.locator('#post-content').fill('# Updated published body')
    await page.locator('#post-save').click()
    await page.wait_for_function("document.querySelector('#post-form')?.dataset.dirty === 'false'")
    assert harness.posts[0]['content'] == '# Updated published body'
    await page.locator('#post-unpublish').click()
    await page.locator('.modal [data-ok]').click()
    await page.locator('#post-save-draft').wait_for()
    assert harness.posts[0]['status'] == 'draft'
    await page.locator('#post-title').fill('Unsaved editor')
    await page.locator('[data-act="lang"]').click()
    await page.locator('.modal [data-close]').click()
    assert await page.locator('#post-title').input_value() == 'Unsaved editor'
    await page.locator('.post-back').click()
    await page.locator('.modal [data-ok]').click()
    await page.locator('.post-list-item').first.wait_for()
    assert harness.posts[0]['title'] == 'Retained edits after server failure'
    await page.locator('a[href="#/posts?edit=new-post"]').first.click()
    await page.locator('#post-delete').click()
    await page.locator('.modal [data-close]').click()
    assert len(harness.posts) == 3
    await page.locator('#post-delete').click()
    await page.locator('.modal [data-ok]').click()
    await page.wait_for_url('**/#/posts')
    await page.locator('.post-list-item').first.wait_for()
    assert len(harness.posts) == 2
    await page.emulate_media(color_scheme='dark')
    await assert_fits(page, 'dark list')
    await page.locator('#posts-search').focus()
    await page.evaluate('window.scrollTo(0, 0)')
    await page.screenshot(path='/tmp/proxvn-posts-' + str(width) + '-' + language + '.png', full_page=True)
    assert not errors, errors
    await context.close()
    return {'width': width, 'language': language, 'api_calls': len(harness.api_calls), 'passed': 'list/filter/HTML/import/create/draft/failure/conflict/preview/publish/update/unpublish/dirty/delete/mobile'}


async def main():
    async with async_playwright() as playwright:
        browser = await playwright.chromium.launch(executable_path='/usr/bin/google-chrome', headless=True, args=['--no-sandbox'])
        results = []
        for width, language in [(1440, 'en'), (375, 'vi')]:
            results.append(await exercise(browser, width, language))
        await browser.close()
        print(json.dumps({'passed': results}, indent=2))


if __name__ == '__main__':
    asyncio.run(main())
