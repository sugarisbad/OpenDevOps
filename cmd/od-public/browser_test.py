import sys
from pathlib import Path
from playwright.sync_api import sync_playwright
origin, mail = sys.argv[1:]
assert origin.startswith('https://127.0.0.1:')
with sync_playwright() as pw:
    browser = pw.chromium.launch(channel='chrome',headless=True)
    for lang,width in [('ru',1366),('en',375)]:
        page=browser.new_page(locale=lang,ignore_https_errors=True,viewport={'width':width,'height':840})
        page.set_default_timeout(7000)
        def click(i):
            with page.expect_response(lambda r:r.url==origin+'/console/api') as response:
                page.locator('nav button').nth(i).click()
            assert response.value.status==200
        page.goto(origin+'/console/')
        assert page.locator('html').get_attribute('lang')==lang
        address=lang+'@example.invalid'
        page.locator('input').first.fill(address)
        click(1)
        for _ in range(100):
            if Path(mail).exists():break
            page.wait_for_timeout(50)
        link=Path(mail).read_text()
        Path(mail).unlink()
        page.goto('about:blank')
        page.goto(link)
        password=page.locator('input').last
        password.fill('only-temporary-lab!')
        click(0)
        page.locator('input').first.fill(address)
        password.fill('only-temporary-lab!')
        click(0)
        page.locator('textarea').fill('CrashLoopBackOff')
        click(0)
        page.wait_for_function("document.querySelector('pre').textContent.includes('state')")
        click(3)
        page.locator('input').first.wait_for()
        assert not page.locator('pre').text_content()
        print('Chrome PASS',lang,width)
        page.close()
    browser.close()
