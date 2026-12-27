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
        scope=page.locator('#project').input_value()
        sample=(Path('../../examples/deployment.diff').read_text())
        assert page.evaluate('''async x=>(await fetch('/console/api',{method:'POST',headers:{'Content-Type':'application/json','X-Console':'1'},body:JSON.stringify(x)})).status''',dict(op='diagnose',project=scope,kind='review',snapshot=sample))==200
        click('advisor')
        assert page.locator('#model-provider').input_value()=='rules'
        page.select_option('#model-provider','qwen')
        click('model-save')
        page.locator('#model-plan').wait_for()
        assert page.locator('#model-plan').is_disabled()
        click('remember')
        with page.expect_download() as ex:click('memory-export')
        assert 'checkout' not in ex.value.path().read_text()
        screen('advice')
        page.once('dialog',lambda dialog:dialog.accept())
        click('forget')
        page.locator('#memory-export').wait_for(state='detached')
        page.select_option('#model-provider','rules')
        click('model-save')
        page.locator('#model-plan').wait_for(state='detached')
        click('dashboard')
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
        if lang=='en':
            page.select_option('#project',label='ops-api')
            page.locator('#start').wait_for()
            reviewer=browser.new_page(locale='ru',ignore_https_errors=True)
            reviewer.goto(origin+'/console/')
            reviewer.fill('#email','ru@example.invalid')
            reviewer.fill('#password','only-temporary-lab!')
            reviewer.click('#submit')
            reviewer.click('#devices')
            reviewer.click('#inbox')
            actor=reviewer.locator('article pre').first.text_content()
            click('devices')
            page.on('dialog',lambda dialog:dialog.accept())
            page.locator('summary').filter(has_text='Setup and LAB limits').click()
            page.get_by_text('Windows · python scripts/native_lab.py',exact=False).first.wait_for()
            page.locator('summary').filter(has_text='Other targets').click()
            for i,word in enumerate(['web@1','--allow-local-docker','nginx.service','terraform report','opentofu report','ansible report','ci report','COMMIT_SHA','FOLDER_ID']):
                page.select_option('#local-source',str(i))
                assert word in page.locator('#local-source').locator('xpath=ancestor::details').first.inner_text()
            click('pair')
            key=page.locator('section article pre').first.text_content()
            assert len(key)==64
            Path(mail+'.pair').write_text(key)
            for _ in range(150):
                if Path(mail+'.joined').exists():break
                page.wait_for_timeout(100)
            click('device')
            page.fill('#reviewer',actor)
            click('assign')
            page.select_option('#device-kind','deployment')
            assert page.locator('#input-hash').is_visible()
            page.select_option('#device-kind','platform')
            assert not page.locator('#input-hash').is_visible()
            assert page.locator('#runner-download').count()==1
            Path(mail+'.watch').touch()
            for _ in range(10):
                page.wait_for_timeout(600)
                click('device')
                if page.locator('#watch-shop').count():break
            click('watch-shop')
            page.locator('article h3').wait_for()
            reviewer.on('dialog',lambda dialog:dialog.accept())
            reviewer.click('#history')
            reviewer.click('#devices')
            reviewer.click('#inbox')
            reviewer.locator('article article button').click()
            reviewer.click('#inbox')
            assert reviewer.locator('#inbox').count()==1
            for _ in range(200):
                if Path(mail+'.done').exists():break
                page.wait_for_timeout(100)
            click('device')
            page.get_by_text('reported',exact=False).first.wait_for()
            page.get_by_text('desired=1 updated=1 ready=1 available=1',exact=False).first.wait_for()
            screen('device')
            click('disconnect')
            page.get_by_text('No active credential').first.wait_for()
            reviewer.close()
            print('PASS UI -> real signed collector -> report -> revoke',flush=True)
        click('logout')
        page.locator('#email').wait_for()
        print('Chrome PASS',lang,width)
        page.close()
    browser.close()
