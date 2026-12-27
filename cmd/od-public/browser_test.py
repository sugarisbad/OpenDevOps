import sys
import os
from pathlib import Path
from playwright.sync_api import sync_playwright
origin,mail=sys.argv[1:]
assert origin.startswith('https://127.0.0.1:')
with sync_playwright() as pw:
    browser=pw.chromium.launch(channel='chrome',headless=True)
    previous=""
    for lang,width in [('ru',1366),('en',375)]:
        page=browser.new_page(locale=lang,ignore_https_errors=True,viewport={'width':width,'height':860})
        page.set_default_timeout(40000)
        page.on('pageerror',lambda e: print('Page error',str(e)[:100],flush=True))
        if os.getenv('OD_WEB_FIXTURE'):
            directory=Path(os.environ['OD_WEB_FIXTURE'])
            for asset in ['worker.js','engine.wasm','wasm_exec.js','examples.json','brand/wordmark-dark.svg','fonts/manrope-cyrillic.woff2','fonts/manrope-latin.woff2']:
                page.route(origin+'/'+asset,lambda route,request,a=asset:route.fulfill(path=directory/a))
        def click(id):
            page.locator('#'+id).click()
        def screen(stage):
            assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
            if stage!='login':assert page.locator('nav button').evaluate_all('(buttons)=>buttons.every(b=>b.scrollWidth<=b.clientWidth+1)')
            if os.getenv('OD_SCREENSHOTS'):
                page.screenshot(path=str(Path(os.environ['OD_SCREENSHOTS'])/(lang+stage+'.png')))
        page.goto(origin+'/console/',wait_until='domcontentloaded')
        page.locator('#login,#register').first.wait_for()
        assert page.locator('html').get_attribute('lang')==lang
        screen('login')
        address=lang+'@example.invalid'
        click('register')
        page.fill('#email',address)
        click('submit')
        for _ in range(120):
            if Path(mail).exists():
                link=Path(mail).read_text()
                if len(link.split('#')[-1])==64 and link!=previous:break
            page.wait_for_timeout(50)
        assert link!=previous
        previous=link
        page.goto('about:blank')
        page.goto(link)
        page.fill('#password','only-temporary-lab!')
        click('submit')
        page.fill('#email',address)
        page.fill('#password','only-temporary-lab!')
        click('submit')
        page.locator('#start').wait_for()
        screen('dashboard')
        click('projects')
        page.fill('#name','ops-api')
        click('create')
        page.locator('#start').wait_for()
        assert len(page.locator('#project').input_value())==36
        click('start')
        page.locator('#file1').set_input_files(dict(name='test.log',mimeType='text/plain',buffer=b'CrashLoopBackOff'))
        page.fill('#f2','CrashLoopBackOff')
        if os.getenv('OD_WEB_FIXTURE'):
            click('offline')
            page.locator('article pre').wait_for()
        click('analyze')
        page.locator('details').first.wait_for()
        click('checks')
        page.select_option('#kind','ci')
        page.fill('#f1','[{"name":"<script>canary</script>","conclusion":"failure","status":"completed"}]')
        click('analyze')
        page.locator('details').first.wait_for()
        assert 'canary' not in page.locator('main').text_content()
        screen('reports')
        page.select_option('#project','')
        page.locator('#start').wait_for()
        assert page.locator('details').count()==0
        click('runner')
        click('issue')
        page.locator('article div pre').first.wait_for()
        click('revoke')
        page.get_by_text('revoked').first.wait_for()
        click('logout')
        page.locator('#email').wait_for()
        print('Chrome PASS',lang,width)
        page.close()
    browser.close()
