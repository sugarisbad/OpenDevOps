// Public console. Only fixed commands and local aliases cross the worker boundary.
(() => {
const root = document.getElementById('console')
const by = id => document.getElementById(id)
const english = document.documentElement.lang === 'en'
const l = (ru,en) => english ? en : ru
const base = english ? '/en/' : '/'
const docs = 'https://github.com/sugarisbad/OpenDevOps/blob/main/docs/'
const manual = docs + l('manual.ru.md','manual.md')
const nav = {
  investigate:l('Расследование','Investigation'), checks:l('Анализ файлов','File checks'),
  incident:l('Инцидент 502','Incident 502'), release:l('Цепочка релиза','Release trace'),
  approvals:l('Согласования','Approvals'), history:l('История','History'), audit:l('Аудит','Audit'),
  integrations:l('Интеграции','Integrations'), setup:l('Установка','Setup')
}
const commands = {
  investigate:['agent investigate',l('Журнал инцидента','Incident log'),'Warning CrashLoopBackOff: previous container terminated OOMKilled'],
  diagnose:['diagnose',l('Журнал или YAML','Log or YAML'),'Warning CrashLoopBackOff: OOMKilled'],
  review:['review','Git diff','diff --git a/Dockerfile b/Dockerfile\n--- a/Dockerfile\n+++ b/Dockerfile\n@@ -0,0 +1 @@\n+FROM nginx:latest\n'],
  ansible:['ansible','Ansible JSON','{"plays":[{"tasks":[{"task":{"name":"demo"},"hosts":{"test":{"failed":true,"changed":false,"unreachable":false}}}]}]}'],
  opentofu:['opentofu','OpenTofu JSON','{"format_version":"1.2","resource_changes":[{"address":"example.demo","change":{"actions":["delete","create"]}}]}']
}
const link = (id,title=nav[id]) => '<a href="#'+id+'">'+title+'</a>'
const go = (id,label) => '<button type="button" id="'+id+'">'+label+'</button>'
const paths = ['#builder','github-actions/','kubernetes-helm/','terraform/','cli/']
const labels = [l('Конструктор кластера','Cluster builder'),'GitHub Actions','Kubernetes + Helm','Terraform','CLI · WASM']
const group = (title,items) => '<div class="group">'+title+'</div>'+items.map(id=>link(id)).join('')
root.innerHTML = `<nav aria-label="${l('Консоль','Console')}">
  ${group(l('Рабочая область','Workspace'),['investigate','checks','integrations','setup'])}
  ${group(l('Сценарий · демо','Scenario · demo'),['incident','release','approvals','history','audit'])}
  <div class="group">${l('Инструменты','Tools')}</div>
  ${paths.map((path,i)=>'<a href="'+base+path+'">'+labels[i]+' ↗</a>').join('')}
</nav><div class="desk">
  <div class="rail"><span>OpenDevOps / v3.0.0</span><span id="signal" role="status"></span></div>
  <div class="modes"><a href="#investigate">${l('Браузер','Browser')}</a> / <a href="#setup">Native CLI · Self-hosted ↗</a></div>
  <div id="view"></div></div>`
const view = by('view')
let worker, timer, pending, ready=false, epoch=0, stage=0, check='diagnose'
function stop(){
  epoch++
  clearTimeout(timer)
  worker?.terminate()
  worker=null
  pending=null
  ready=false
}
function fail(){
  stop()
  by('signal').textContent=l('Сбой WASM','WASM failed')
  if(by('notice')) by('notice').textContent=l('Не удалось выполнить проверку. Очистите сеанс и повторите.','Check failed. Clear the session and retry.')
  if(by('clearLocal')) by('clearLocal').disabled=false
}
function startLocal(){
  by('signal').textContent=l('Загрузка WASM…','Loading WASM…')
  timer=setTimeout(fail,30000)
  try {worker=new Worker('/worker.js')} catch {fail();return}
  const w=worker
  w.onerror=()=>{if(w===worker)fail()}
  w.onmessage=({data})=>{
    if(w!==worker)return
    clearTimeout(timer)
    if(data.failed===true)return fail()
    if(data.ready===true){
      ready=true
      by('signal').textContent=l('● WASM · локально','● WASM · local')
      if(by('runLocal')) lock(false)
    }else if(pending){
      pending=null
      lock(false)
      if(data.error)by('notice').textContent=l('Проверьте формат файла и выбранную команду.','Check the file format and selected command.')
      else result(data)
    }
  }
}
function lock(value){
  for(const el of view.querySelectorAll('#local input,#local button:not(#clearLocal),#local select'))el.disabled=value
}
const tips={
  provide_incident_log:l('Нет совпадений. Нужны строки с ошибкой и контекстом.','No match. Include error lines and context.'),
  provide_followup_log:l('Добавьте более поздний журнал того же сервиса и повторите анализ.','Add a later log from the same service and run again.'),
  inspect_affected_component:l('Сигнал повторился. Проверьте затронутый компонент.','Signal repeated. Inspect the affected component.'),
  verify_service_health:l('Сигнал не подтверждён. Проверьте доступность сервиса отдельно.','Signal unconfirmed. Check service health separately.'),
  policy_denied:l('Сократите ввод до 64 КиБ и 1024 переносов строк.','Limit input to 64 KiB and 1,024 newlines.')
}
function result(data){
  const box=by('analysis')
  box.replaceChildren()
  const add=(tag,text,parent=box)=>{
    const item=document.createElement(tag)
    item.textContent=text
    parent.append(item)
    return item
  }
  if(data.state){
    add('small',l('Гипотеза по правилам','Rule-based hypothesis'))
    add('h3',data.priority ? data.priority+' · '+data.title : l('Недостаточно данных','Insufficient data'))
    if(data.evidence?.length){
      if(data.evidence.length>30)add('p',l('Первые 30 совпадений. Полный список в JSON.','First 30 matches. See JSON for the full list.'))
      add('small',l('Свидетельства','Evidence'))
      for(const e of data.evidence.slice(0,30))add('p',e.rule+' / '+(e.source==='followup'?'f2':'f1')+l(' · строка ',' · line ')+e.line)
    }
    if(data.advice){add('small',l('Рекомендация · EN','Recommendation'));add('p',data.advice)}
    add('h3',l('Следующий шаг','Next step'))
    add('p',tips[data.next]||data.next||data.state)
  }else{
    add('h3',l('Отчёт по файлу','File report'))
    for(const [key,v] of Object.entries(data)){
      if(typeof v==='number'||Array.isArray(v))add('p',key+' · '+(Array.isArray(v)?v.length:v))
    }
    for(const row of (data.findings||[]).slice(0,10))add('p',[row.id,row.title,row.message].filter(Boolean).join(' · '))
  }
  const details=add('details','')
  details.open=!data.state
  add('summary',l('Полный отчёт JSON','Full JSON report'),details)
  add('pre',JSON.stringify(data,null,2),details)
  box.focus()
}
async function inspect(sample){
  if(!ready||pending)return
  const id=++epoch
  pending=id
  lock(true)
  by('notice').textContent=''
  by('analysis').replaceChildren()
  try{
    const [name,,example]=commands[check]
    const files={}
    if(sample){
      by('local').reset()
      if(by('kind'))by('kind').value=check
      files.f1=example
      by('notice').textContent=l('Пример · синтетические данные','Example · synthetic data')
    }else{
      const first=by('primary').files[0],second=by('later')?.files[0]
      if(!first)throw Error(l('Выберите файл.','Choose a file.'))
      const limit=check==='investigate'?65536:262144
      if(first.size+(second?.size||0)>limit)throw Error(l('Превышен лимит файла.','File size limit exceeded.'))
      const read=async file=>{
        let text
        try{text=new TextDecoder('utf-8',{fatal:true}).decode(await file.arrayBuffer())}catch{}
        if(!text?.trim()||text.includes('\0'))throw Error(l('Нужен непустой текст UTF-8.','Provide non-empty UTF-8 text.'))
        return text
      }
      files.f1=await read(first)
      if(second)files.f2=await read(second)
    }
    if(epoch!==id)return
    timer=setTimeout(fail,12000)
    worker.postMessage({kind:'cli',files,command:name+' f1'+(files.f2?' f2':'')})
  }catch(e){
    if(epoch!==id)return
    by('notice').textContent=e.message
    pending=null
    lock(false)
  }
}
function local(agent){
  view.innerHTML+=`<p>${agent?l('Сопоставьте два снимка одного сервиса. Агент использует локальные правила без вызова модели.','Compare two snapshots of one service. The agent uses local rules without a model call.'):l('Выберите формат и проверьте локальную выгрузку.','Choose a format and check a local export.')}</p>
    <div class="split">
    <form id="local" autocomplete="off">
      <small>${agent?'01 / '+l('Источники','Sources'):l('Команда','Command')}</small>
      ${agent?'':'<label>'+l('Вид анализа','Check type')+'<select id="kind">'+Object.keys(commands).slice(1).map(k=>'<option '+(k===check?'selected':'')+'>'+k+'</option>').join('')+'</select></label>'}
      <label>f1 · ${commands[check][1]}<input id="primary" type="file"></label>
      ${agent?'<label>f2 · '+l('Повторный журнал (необязательно)','Follow-up log (optional)')+'<input type="file" id="later"></label>':''}
      <p>UTF-8 · ${agent?'64':'256'} KiB · ${l('Только в этой вкладке. Сначала удалите секреты.','Only in this tab. Remove secrets first.')}</p>
      <div class="row"><button id="runLocal">${l('Проверить','Analyze')} →</button>${go('sample',l('Пример','Example'))}${go('clearLocal',l('Очистить','Clear'))}</div>
      <p role="alert" id="notice"></p>
    </form>
    <section id="analysis" tabindex="-1" aria-live="polite"><small>02 / ${l('Результат','Result')}</small>
      <div class="empty"><img width="62" height="62" alt="" src="/mark.svg">
      <h3>${l('Ожидание данных','Waiting for input')}</h3>
      <p>${l('Выберите файл или запустите пример.','Choose a file or try an example.')}</p></div>
    </section></div>
    <div class="strip"><span>${l('Учебный инцидент','Practice incident')} / checkout</span>${link('incident',l('Разобрать HTTP 502 →','Explore HTTP 502 →'))}</div>`
  by('local').onsubmit=e=>{e.preventDefault();inspect(false)}
  by('sample').onclick=()=>inspect(true)
  by('clearLocal').onclick=()=>{if(pending||!ready)stop();render();by('heading').focus()}
  if(by('kind'))by('kind').onchange=e=>{check=e.target.value;render();by('kind').focus()}
  by('local').onchange=e=>{
    if(e.target.type==='file'){
      by('analysis').textContent=l('Данные изменились. Запустите проверку.','Input changed. Run the check again.')
      by('notice').textContent=''
    }
  }
  lock(!ready)
  if(!worker)startLocal()
}
const steps=[
  [l('Сбой после релиза','Release incident'),'HTTP 502 · 0/1 Ready · 0 endpoints'],
  [l('Проверка изменения','Change review'),'GET /ready · 8081 → 8080'],
  [l('Согласовано','Approved'),'reviewer · demo-42'],
  [l('Повторная проверка','Recheck'),'HTTP 200 · 1/1 Ready · 1 endpoint']
]
function demo(page){
  const title=l('Учебный сценарий · все данные вымышлены. Действия не отправляются на сервер.','Simulation · all data is synthetic. No actions reach a server.')
  const next=[l('Открыть diff','Inspect diff'),l('Согласовать в демо','Simulate approval'),l('Смоделировать исправление','Simulate repair')]
  const events=['alert / gateway · 502','operator / review requested','reviewer / approved · demo-42','runner / simulated · HTTP 200']
  view.innerHTML+=`<p class="sim">${title}</p>
    <p>lab / checkout · INC-042</p>
    <ol class="timeline">${steps.map(([label,text],i)=>'<li class="'+(i<=stage?'done':'')+'"><small>0'+(i+1)+'</small><strong>'+label+'</strong><span>'+(i<=stage?text:'—')+'</span></li>').join('')}</ol>`
  const box=document.createElement('section')
  view.append(box)
  if(page==='release'){
    box.innerHTML='<h3>GitFlic → CI → OCI → Kubernetes</h3><pre>demo/checkout @ abc1234\n  ↳ run #42 · build passed\n  ↳ sha256:09af…c812\n  ↳ lab / Deployment checkout · rev 17\n  ↳ imageID sha256:09af…c812</pre><p>'+l('Дайджесты в примере совпали. Подпись не проверялась. Ошибка в порте проверки готовности.','Example digests match. Signature not verified. The readiness probe uses the wrong port.')+'</p>'+link('incident')
  }else if(page==='audit'||page==='history'){
    box.innerHTML=events.slice(0,stage+1).map((e,i)=>'<p>10:0'+i+' UTC · '+(page==='audit'?e:steps[i].join(' / '))+'</p>').join('')+link('incident')
  }else{
    box.innerHTML='<h3>'+steps[stage][0]+'</h3><p>'+steps[stage][1]+'</p>'
    if(stage)box.innerHTML+='<pre>lab / Deployment checkout · api\nreadinessProbe.httpGet.port\n− 8081\n+ 8080</pre>'
    else box.innerHTML+='<p>'+l('Сервис слушает 8080, проверка обращается на 8081.','Service listens on 8080. The probe targets 8081.')+'</p>'
    if(stage===1)box.innerHTML+='<p>'+l('Заявка demo-42 от оператора. Следующий шаг имитирует решение независимого согласующего.','Operator request demo-42. The next step simulates an independent reviewer.')+'</p>'
    if(stage===3)box.innerHTML+='<p>'+l('Доступность восстановлена в симуляции. Нет данных о задержке и доле ошибок.','Availability restored in the simulation. Latency and error rates are unknown.')+'</p>'
    box.innerHTML+='<div class="row">'+(stage<3?go('advance',next[stage]):link('audit'))+(stage?go('restart',l('Начать заново','Restart')):'')+link('release')+'</div>'
    if(by('advance'))by('advance').onclick=()=>{stage++;if(stage===1&&page!=='approvals')location.hash='approvals';else{render();by('heading').focus()}}
    if(by('restart'))by('restart').onclick=()=>{stage=0;render()}
  }
}
const catalog=[
 ['Yandex Cloud','Offline · Native CLI · Preview',l('JSON проекта, Managed Kubernetes и группы узлов','Project JSON, Managed Kubernetes and node groups')],
 ['Selectel','Native CLI · Preview',l('Диагностика MKS','MKS diagnostics')],
 ['VK Cloud / Cloud.ru Evolution','Native CLI · Preview',l('Выгрузки VM и планов не доказывают принадлежность кластера','VM exports and plans cannot establish cluster identity')],
 ['MWS / Timeweb Cloud','Native CLI · Preview',l('Только сверка инвентаря','Inventory matching only')],
 ['GitFlic / GitVerse / SourceCraft','Native CLI · Self-hosted · Preview',l('Цепочка по выгрузкам. Без точного SHA результат неизвестен.','Export trace. Unknown without exact SHA.')],
 ['GigaChat / YandexGPT','Native CLI · Preview',l('Модельные подсказки по явному выбору','Opt-in model advice')],
 ['Kubernetes / Helm','Offline · Native CLI',l('Сопоставление снимков событий, подов и релизов','Correlate events, pods and releases')],
 ['Terraform / OpenTofu / Ansible','Offline · Native CLI',l('Анализ планов и отчётов JSON','JSON plans and reports')],
 ['GitHub Actions / Git diff','Offline',l('Диагностика сборок и проверка изменений','Build failures and change review')],
 ['Prometheus / Loki / Grafana / Alertmanager','Native CLI · Self-hosted',l('Анализ снимков мониторинга','Monitoring snapshots')],
 ['OIDC','Self-hosted · Preview',l('Внешний вход требует проверки с вашим IdP','Validate with your own IdP')],
 ['Kubernetes / Helm / Compose / IaC / Ansible','Lab only',l('Ограниченные изменения и откат с отдельными согласованиями','Scoped repair and rollback with separate approvals')]
]
function directory(){
  view.innerHTML+='<p>'+l('Preview — проверено на тестовых данных, без подтверждения в реальном аккаунте. Lab only — только одноразовый стенд.','Preview uses test data without live account validation. Lab only requires a disposable environment.')+'</p><label>'+l('Фильтр по режиму','Filter by mode')+'<select id="filter"><option value="">'+l('Все','All')+'</option>'+['Offline','Native CLI','Self-hosted','Preview','Lab only'].map(x=>'<option>'+x+'</option>').join('')+'</select></label><div id="directory"></div><a href="'+docs+'regional.md">'+l('Российские интеграции','Regional integrations')+' ↗</a>'
  by('filter').onchange=()=>{by('directory').innerHTML=catalog.filter(r=>r[1].includes(by('filter').value)).map(([name,tags,info])=>'<div><strong>'+name+'</strong><span>'+tags+'</span><p>'+info+'</p></div>').join('')}
  by('filter').onchange()
}
function setup(){
  view.innerHTML+=`<section><h3>Offline · WASM</h3><p>${l('После загрузки движка отключите сеть и анализируйте очищенные снимки. Нет shell, SSH или подключения к API.','Once the engine loads, disconnect and analyze sanitized snapshots. No shell, SSH or API connections.')}</p><a href="${base}cli/">CLI · WASM →</a></section>
  <section><h3>Native CLI</h3><p>${l('Скачайте бинарник для своей ОС, проверьте SHA256SUMS и запустите локально.','Download the binary for your OS, verify SHA256SUMS and run locally.')}</p><pre>opendevops version
opendevops agent investigate &lt; incident.log</pre><a href="https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.0.0">GitHub Releases ↗</a></section>
  <section><h3>Self-hosted</h3><p>${l('Создайте закрытый access.txt с проектом, ролями и хешами отдельных токенов по инструкции. Запустите в POSIX-оболочке. Откройте локальный адрес и войдите как оператор. Не вводите ключи на этом сайте.','Create a private access.txt with project, roles and separate token hashes per the guide. Run in a POSIX shell. Open the local URL and sign in as operator. Never enter credentials here.')}</p><pre>opendevops tasks serve &lt; access.txt</pre><a href="${manual}">${l('Инструкция по настройке','Configuration guide')} ↗</a></section>`
}
let current=''
function render(){
  const page=current
  const agent=page==='investigate'
  view.innerHTML='<h1 id="heading" tabindex="-1">'+nav[page]+'</h1>'
  if(agent||page==='checks')local(agent)
  else if(page==='integrations')directory()
  else if(page==='setup')setup()
  else demo(page)
}
function route(){
  const hash=location.hash.slice(1)
  const tool=tabs.find(a=>a.pathname===location.pathname)
  const utility=location.pathname!==base||hash==='builder'
  by('utilities').hidden=!utility
  root.hidden=utility
  by('help').hidden=!utility
  if(utility){
    if(current){stop();view.replaceChildren();current=''}
    if(tool)choose(tool.dataset.tool)
    if(hash==='builder')by('language').href+='#builder'
    return
  }
  if(worker&&pending)stop()
  const page=Object.hasOwn(nav,hash)?hash:'investigate'
  if(current===page&&view.childElementCount)return
  if(!current)resetUtility()
  current=page
  check=page==='investigate'?'investigate':'diagnose'
  by('language').href=(english?'/':'/en/')+'#'+page
  document.title=nav[page]+' · OpenDevOps'
  root.querySelectorAll('nav a').forEach(a=>{
    if(a.hash==='#'+page)a.setAttribute('aria-current','page')
    else a.removeAttribute('aria-current')
  })
  render()
  if(!worker)startLocal()
  if(hash){
    by('heading').focus({preventScroll:true})
    const active=root.querySelector('nav [aria-current]')
    if(active)active.parentElement.scrollLeft=active.offsetLeft-active.parentElement.offsetLeft-10
    root.scrollIntoView({block:'nearest'})
  }
}
window.addEventListener('hashchange',route)
window.addEventListener('pagehide',()=>{stop();view.replaceChildren();stage=0})
route()
})()
