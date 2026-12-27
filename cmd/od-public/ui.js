'use strict'
const $=q=>document.querySelector(q), out=$('output'),main=$('main')
let en=navigator.language.startsWith('en'),token=location.hash.slice(1),busy=false,active=false,project='',projects=[],reports=[],mode=token?'confirm':'login',view='dashboard',kind='logs'
history.replaceState(null,'','/console/')
const t=(a,b)=>en?b:a
const art=()=>$('#figure').content.cloneNode(true)
function node(parent,tag,text='',cls=''){
 const e=document.createElement(tag);e.className=cls;e.textContent=text;parent.append(e);return e
}
function action(parent,title,fn,cls='',id=''){
 const b=node(parent,'button',title,cls);b.type='button';b.onclick=()=>task(fn);if(id)b.id=id;return b
}
function field(parent,title,type,id){
 const l=node(parent,'label',title),e=node(l,['textarea','select'].includes(type)?type:'input')
 if(e.tagName==='INPUT')e.type=type
 e.id=id;return e
}
function note(text,error=false){out.className=error?'error':'';out.textContent=text}
function reset(){active=false;reports=[];projects=[];project='';mode='login';view='dashboard';main.replaceChildren();$('#scope').replaceChildren();draw()}
async function task(fn){
 if(busy)return
 busy=true;document.body.inert=true
 note(t('Проверяем…','Checking…'))
 try{const msg=await fn();note(typeof msg==='string'?msg:'')}
 catch(err){
 const code=Number(err.message)
 if(code===401&&active)reset()
 note(({400:t('Проверьте поля и размер файла.','Check fields and file size.'),401:t('Проверьте данные входа или срок действия ссылки и сессии.','Check credentials, session or link expiry.'),403:t('Нет доступа к проекту.','Project access denied.'),409:t('Имя уже занято или достигнут лимит.','Duplicate name or project limit reached.'),413:t('Файл слишком большой.','File too large.'),422:t('Формат не подходит. Проверьте тип и полноту выгрузки.','Invalid format. Check type and completeness.'),429:t('Слишком много запросов. Повторите позже.','Rate limit reached. Try later.')})[code]||t('Не удалось завершить запрос. Проверьте подключение и входные данные.','Request failed. Check connection and inputs.'),true)
 }finally{busy=false;document.body.inert=false}
}
async function api(op,args={}){
 const r=await fetch('/console/api',{method:'POST',headers:{'Content-Type':'application/json','X-Console':'1'},body:JSON.stringify({op,...args}),redirect:'error',signal:AbortSignal.timeout(20000)})
 if(!r.ok)throw Error(String(r.status))
 return r.json()
}
function auth(){
 const intro=$('#intro'),card=$('#card')
 intro.replaceChildren(art());card.replaceChildren()
 node(intro,'div','OpenDevOps   /   3.1','kicker')
 node(intro,'h1',t('От сигнала до причины сбоя','From signal to root cause'))
 node(intro,'p',t('Сравнивайте журналы, проверяйте планы и сохраняйте результаты в личных проектах.','Compare logs, review plans and keep results in private projects.'))
 const labels={login:t('Войти','Sign in'),register:t('Создать аккаунт','Create account'),reset:t('Сбросить пароль','Reset password'),confirm:t('Задать пароль','Set password')}
 node(card,'div',t('Личный кабинет','Workspace'),'kicker')
 node(card,'h2',labels[mode])
 const login=mode==='login',confirming=mode==='confirm'
 node(card,'p',login?t('Используйте подтверждённый адрес почты.','Use your verified email address.'):confirming?t('Не менее 12 символов.','Use at least 12 characters.'):t('Ссылка из письма действует 20 минут.','The email link expires in 20 minutes.'))
 const email=confirming?null:field(card,'Email','email','email')
 if(email){email.autocomplete='username';email.required=true;email.placeholder='you@example.com'}
 const pass=login||confirming?field(card,t('Пароль','Password'),'password','password'):null
 if(pass){pass.autocomplete=login?'current-password':'new-password';pass.required=true;pass.minLength=12;pass.maxLength=256}
 const submit=action(card,labels[mode],async()=>{
  if(email&&!email.reportValidity()||pass&&!pass.reportValidity())return
  const body={}
  if(email)body.email=email.value.trim()
  if(pass){body.password=pass.value;pass.value=''}
  if(confirming)body.token=token
  await api(mode,body)
  if(login){await enter();return}
  token='';mode='login';draw()
  return confirming?t('Пароль установлен. Войдите.','Password set. Sign in.'):t('Если запрос допустим, проверьте почту и папку «Спам».','If eligible, check your inbox and spam folder.')
 },'primary','submit')
 card.onkeydown=e=>{if(e.key==='Enter'&&e.target.tagName==='INPUT')submit.click()}
 for(const k of login?['register','reset']:['login'])action(card,labels[k],()=>{mode=k;token='';auth()},k==='reset'?'quiet':'',k)
 node(card,'hr').style.border='1px solid #253445'
 node(card,'a',t('Без входа · Локальные инструменты ↗','Continue offline · Browser tools ↗')).href=en?'/en/':'/'
}
function kinds(){return {logs:t('Расследование','Investigation'),cluster:'Kubernetes / Helm',sre:'SRE · Alert replay',review:'Git diff',ci:'GitHub Actions',release:t('Релиз · RU','Release · RU'),oci:'OCI · Digest',compose:'Docker Compose',terraform:'Terraform',opentofu:'OpenTofu',ansible:'Ansible',disk:'Linux · Disk',service:'Linux · systemd',pressure:'Linux · PSI',memory:'Linux · Memory',yandex:'Yandex Cloud',selectel:'Selectel',vk:'VK Cloud'}}
const base=()=>en?'/en/':'/'
async function enter(){
 const list=await api('projects'),rows=await api('history')
 projects=list;reports=rows;active=true;view='dashboard';project='';draw()
}
async function change(id){
 const rows=await api('history',{project:id})
 project=id;reports=rows;view='dashboard';draw()
}
function go(name){view=name;draw();window.scrollTo(0,0)}
function draw(){
 document.documentElement.lang=en?'en':'ru';$('#lang').textContent=en?'RU':'EN'
 $('header a').href=base()
 $('#auth').hidden=active;$('#workspace').hidden=!active;$('#logout').hidden=!active
 if(!active)return auth()
 $('#card').replaceChildren();$('#intro').replaceChildren()
 $('#logout').textContent=t('Выйти','Sign out')
 const scope=$('#scope');scope.textContent=t('Проект','Project')
 const sel=node(scope,'select');sel.id='project'
 sel.add(new Option(t('Личный','Personal'),''))
 for(const p of projects)sel.add(new Option(p.name,p.id))
 sel.value=project;sel.onchange=()=>{const id=sel.value;sel.value=project;task(()=>change(id))}
 const nav=$('nav');nav.replaceChildren()
 const pages={advisor:'AI',dashboard:t('Обзор','Overview'),checks:t('Проверки','Checks'),history:t('История','History'),projects:t('Проекты','Projects'),runner:t('Импорт','Upload'),devices:t('Агенты','Agents'),tools:t('Инструменты','Tools')}
 for(const [key,title] of Object.entries(pages))action(nav,title,async()=>{if(key==='history')reports=await api('history',{project});go(key)},'',key).setAttribute('aria-current',String(key===view))
 main.replaceChildren();node(main,'div','OpenDevOps   /   '+sel.selectedOptions[0].text,'kicker')
 node(main,'h1',pages[view])
 if(view==='dashboard'){
  const hero=node(main,'div','','box hero'),left=node(hero,'div')
  node(left,'div',t('Агент · Режим правил','Agent · Rules mode'),'kicker')
  node(left,'h2',t('Что произошло после релиза?','What changed after the release?'))
  node(left,'p',t('Добавьте журнал сбоя и повторную проверку. Сопоставим сигналы и покажем следующие действия.','Add an incident log and a follow-up. Compare evidence and see next steps.'))
  action(left,t('Начать расследование →','Start investigation →'),()=>{kind='logs';go('checks')},'primary','start');hero.append(art())
  const stats=node(main,'div','','grid')
  for(const [n,title] of [[reports.length,t('Отчётов в проекте','Project reports')],[new Set(reports.map(x=>x.kind||'logs')).size,t('Типов проверок','Check types')],[projects.length+1,t('Мои проекты','My projects')]]){
   const b=node(stats,'article');node(b,'div',n,'num');node(b,'small',title)
  }
  node(main,'h2',t('Последние проверки','Recent checks'));historyList(4)
 }
 if(view==='checks')checks()
 if(view==='history'){
  const row=node(main,'div','','row')
  if(reports.length){
   action(row,t('Экспорт JSON','Export JSON'),()=>download(reports))
   action(row,t('Очистить проект','Clear project history'),async()=>{if(confirm(t('Удалить все отчёты выбранного проекта?','Delete all reports for this project?'))){reports=await api('clear',{project});draw()}},'danger')
  }
  historyList(20)
 }
 if(view==='projects'){
  const box=node(main,'article');node(box,'h2',t('Новый проект','New project'))
  node(box,'p',t('Доступ только у вас. В каждом проекте хранятся последние 20 отчётов. До 12 дополнительных проектов.','Owner only. Last 20 reports per project. Up to 12 extra projects.'))
  const n=field(box,t('Имя · латиница, цифры, . _ -','Name · letters, digits, . _ -'),'text','name');n.maxLength=40;n.placeholder='payments-staging'
  action(box,t('Создать проект','Create project'),async()=>{projects=await api('create',{name:n.value});await change(projects.find(x=>x.name===n.value).id)},'primary','create')
  for(const opt of sel.options)action(node(main,'article'),opt.text+' →',()=>change(opt.value))
 }
 if(view==='runner')runner()
 if(view==='devices')devices();if(view==='advisor')advisorPage()
 if(view==='tools'){
  node(main,'p',t('Данные браузерных инструментов остаются во вкладке. Для активных подключений нужен собственный сервер.','Browser tools keep inputs in this tab. Live connections require your own server.'))
  for(const [url,label] of [['cli/','WASM CLI'],['kubernetes-helm/','Kubernetes / Helm'],['terraform/','Terraform'],['github-actions/','GitHub Actions'],['#integrations',t('Каталог интеграций','Integration catalog')],['#setup','Self-hosted']])node(node(main,'article'),'a',label+' ↗').href=base()+url
  node(main,'p',t('Облака РФ · анализ выгрузок. Подключения к API в статусе preview. Модели и операции SSH настраиваются на вашей стороне.','Russian clouds · snapshot review. Hosted APIs are preview. Configure AI and SSH privately.'))
 }
}
function download(v){
 const a=document.createElement('a'),u=URL.createObjectURL(new Blob([JSON.stringify(v,null,2)],{type:'application/json'}))
 a.href=u;a.download='opendevops-report.json';a.click();setTimeout(()=>URL.revokeObjectURL(u),5000)
}
function historyList(limit){
 const box=node(main,'article')
 if(!reports.length){node(box,'h3',t('Пока нет отчётов','No reports yet'));node(box,'p',t('Здесь появятся результаты серверных проверок.','Run a server check to see results here.'));action(box,t('Выбрать проверку','Choose check'),()=>go('checks'));return}
 for(const [i,r] of reports.slice(0,limit).entries()){
  const d=node(box,'details');d.open=i===0&&view==='history'
  const head=node(d,'summary'),data=r.summary||r
  node(head,'span',kinds()[r.kind||'logs']+' · '+new Date(r.at).toLocaleString(en?'en-GB':'ru-RU'))
  if(r.source)node(d,'span',r.source,'pill')
  if(data.state)node(d,'span',data.state,'pill')
  if(data.title)node(d,'h3',data.title)
  if(data.advice)node(d,'p',data.advice)
  if(data.evidence)for(const e of data.evidence)node(d,'div',e.source+' · '+e.rule+' · '+t('строка ','line ')+e.line)
  if(data.next)node(d,'p',t('Далее · ','Next · ')+data.next)
  if(!data.journal){
   for(const obj of Array.isArray(data)?data:[data]){
    const row=node(d,'div','','row')
    for(const [key,value] of Object.entries(obj))if(value!=null&&typeof value!=='object')node(row,'code',key+' · '+value,'pill')
   }
  }
  const raw=node(d,'details');node(raw,'summary',t('Доказательства · JSON','Evidence · JSON'));node(raw,'pre',JSON.stringify(data,null,2))
  action(d,t('Скачать отчёт','Download report'),()=>download(r))
 }
}
function checks(){
 const box=node(main,'section','','box')
 const sel=field(box,t('Тип проверки','Check type'),'select','kind')
 for(const [id,title] of Object.entries(kinds()))sel.add(new Option(title,id))
 sel.value=kind;sel.onchange=()=>{kind=sel.value;note('');draw()}
 const cluster=kind==='cluster',local=cluster||['logs','review','ci','ansible','opentofu','terraform'].includes(kind)
 const hints={logs:t('Журнал инцидента и необязательная повторная проверка','Incident log and optional follow-up'),cluster:'kubectl get pods, events · Helm list · JSON',sre:'OpenDevOps SRE replay · JSON',review:'git diff',release:'OpenDevOps ru release · JSON',oci:'Repository, CI, Deployment, Runtime, OS, Architecture · JSON',compose:'ID, Project, Service, State, Health, Restarts, Networks · JSON[]',terraform:'terraform show -json',opentofu:'tofu show -json',ci:'GitHub Actions jobs · JSON',ansible:'Ansible JSON callback',memory:'MemTotal + MemAvailable · /proc/meminfo',service:'systemctl show · LoadState, ActiveState',pressure:'/proc/pressure · PSI',disk:'df · Use%'}
 node(box,'p',hints[kind]||t('Инвентаризация ВМ · JSON','VM inventory · JSON'))
 const ns=cluster?field(box,'Namespace','text','namespace'):null
 if(ns)ns.value='default'
 const inputs=[]
 for(const title of cluster?['Pods','Events','Helm releases']:kind==='logs'?[t('Исходный журнал','Initial log'),t('После изменения · необязательно','Follow-up · optional')]:[t('Содержимое файла','File contents')]){
  const area=field(box,title,'textarea','f'+(inputs.length+1));inputs.push(area)
  area.placeholder=t('Вставьте текст или выберите файл ниже','Paste text or select a file below')
  const file=field(box,t('Импорт','Import'),'file','file'+inputs.length)
  file.onchange=()=>task(async()=>{area.value='';const f=file.files[0];if(!f)return;if(f.size>512*1024)throw Error('413');area.value=await f.text()})
 }
 const result=node(main,'article');result.hidden=true
 const row=node(box,'div','','row')
 if(local)action(row,t('Локально · WASM','Local · WASM'),async()=>{
  result.hidden=true
  if(!inputs[0].value.trim()||cluster&&(!/^[a-z0-9-]{1,63}$/.test(ns.value)||inputs.some(x=>!x.value.trim())))throw Error('400')
  const command=cluster?'cluster '+ns.value+' f1 f2 f3':kind==='logs'?'agent investigate f1'+(inputs[1].value?' f2':''):kind+' f1'
  const files=Object.fromEntries(inputs.map((x,i)=>['f'+(i+1),x.value]))
  const worker=new Worker('/worker.js')
  try{
   const data=await new Promise((resolve,reject)=>{
    const timer=setTimeout(()=>reject(Error('timeout')),40000)
    worker.onerror=()=>{clearTimeout(timer);reject(Error('worker'))}
    worker.onmessage=({data})=>{if(data.ready){worker.postMessage({kind:'cli',command,files});return}
     clearTimeout(timer);if(data.failed||data.error)reject(Error('422'));else resolve(data.output||data)}
   })
   result.replaceChildren();result.hidden=false;node(result,'h2',t('Локальный результат','Local result'));node(result,'pre',typeof data==='string'?data:JSON.stringify(data,null,2))
  }finally{worker.terminate()}
 },'','offline')
 if(!cluster)action(row,t('Проверить и сохранить','Analyze and save'),async()=>{
  const snapshot=inputs[0].value,follow=inputs[1]?.value||''
  if(new TextEncoder().encode(snapshot+follow).length>16384)throw Error('413')
  reports=await api('diagnose',{project,kind,snapshot,follow});go('history')
 },'primary','analyze')
 action(row,t('Очистить','Clear'),()=>draw(),'quiet')
 node(box,'p',cluster?t('Только в браузере.','Browser only.'):t('«Проверить и сохранить» отправляет до 16 КиБ на сервер. Удалите секреты заранее. В истории остаётся сводка.','Analyze and save sends up to 16 KiB to the server. Remove secrets first. Only the summary is retained.'))
}
$('#lang').onclick=()=>{en=!en;draw()}
$('#logout').onclick=()=>task(async()=>{await api('logout');reset()})
if(token)draw()
else task(async()=>{try{await enter()}catch(err){reset();if(err.message!=='401')throw err}})
function runner(){
 const body=node(main,'article')
 node(body,'h2',t('Подключить локальный сборщик','Connect a local collector'))
 node(body,'p',t('Разрешение действует 10 минут для одного отчёта в выбранный проект. Новое разрешение отзывает предыдущее. Входа в проект или удалённого запуска команд нет.','A grant accepts one report for this project within 10 minutes. A new grant replaces the previous one. No project login or remote commands.'))
 const choice=field(body,t('Разрешённая проверка','Allowed check'),'select','allow')
 for(const k of ['memory','disk','service','ci','ansible','compose','terraform','opentofu'])choice.add(new Option(kinds()[k],k))
 node(body,'p',t('Соберите CLI из проверенной ветки. Память берётся из /proc/meminfo, для остальных проверок нужен обезличенный файл. Содержимое передаётся на сервер.','Build the CLI from reviewed source. Memory reads /proc/meminfo. Other checks require a sanitized file. Its contents are sent to the server.'))
 const cmd=node(body,'pre')
 function preview(){cmd.textContent='go build ./cmd/od-submit\n./od-submit '+choice.value+(choice.value==='memory'?'':' snapshot.txt')}
 preview();choice.onchange=preview
 const row=node(body,'div','','row')
 const result=node(body,'div')
 const timeline=node(main,'article')
 async function refresh(){
  const list=await api('tickets',{project})
  timeline.replaceChildren()
  node(timeline,'h2',t('Последние разрешения','Recent grants'))
  if(!list.length)node(timeline,'p',t('Разрешений пока нет','No grants yet'))
  for(const entry of list){
   const line=node(timeline,'div','','row')
   node(line,'time',new Date(entry.issued).toLocaleString(en?'en-GB':'ru-RU'));node(line,'strong',kinds()[entry.kind]);node(line,'span',entry.state,'pill')
  }
 }
 action(row,t('Выдать код','Issue code'),async()=>{
  result.replaceChildren()
  const grant=await api('issue',{project,kind:choice.value})
  choice.disabled=true
  node(result,'p',t('Введите код только в свой CLI. Действует до ','Use only in your CLI. Expires at ')+new Date(grant.expires).toLocaleTimeString())
  const text=node(result,'pre',grant.ticket)
  setTimeout(()=>{text.textContent=''},Math.max(0,Date.parse(grant.expires)-Date.now()))
  await refresh()
 },'primary','issue')
 action(row,t('Отозвать','Revoke'),async()=>{await api('revoke',{project});choice.disabled=false;result.replaceChildren();await refresh()},'danger','revoke')
 action(row,t('Статус','Status'),refresh,'','tickets')
 node(timeline,'p',t('Нажмите «Статус», чтобы получить журнал.','Select Status to fetch the log.'))
}

function devices(){
 const lab=k=>/^(terraform|tofu)-(repair|rollback)$/.test(k)
 const target='LAB · terraform_data.probe /input '

 const control=node(main,'article'),inbox=node(main,'article')
 const status=node(main,'section')
 const title={platform:t('ОС и архитектура','OS and architecture'),memory:t('Доступная память Linux, %','Linux available memory, %'),deployment:'Kubernetes Deployment',helm:'Helm',compose:'Docker Compose',terraform:'Terraform',opentofu:'OpenTofu',ansible:'Ansible',ci:'GitHub Actions',systemd:'Linux systemd','terraform-repair':'Terraform · '+target+'8081 → 8080','terraform-rollback':'Terraform · '+target+'8080 → 8081','tofu-repair':'OpenTofu · '+target+'8081 → 8080','tofu-rollback':'OpenTofu · '+target+'8080 → 8081'}
 function preview(box,j){
  node(box,'h3',title[j.Plan.Kind]||j.Plan.Kind)
  node(box,'p',j.State+' · '+t('до ','until ')+new Date(j.Deadline*1000).toLocaleString())
  const p=j.Plan
  if(p.Kind.startsWith('watch-')){
 node(box,'p',(title[p.Kind.slice(6)]||p.Kind.slice(6))+' · '+p.Alias)
 node(box,'small',t('Сверьте отпечаток цели в терминале владельца','Match this target fingerprint in the owner’s terminal'))
 node(box,'pre',p.Input)
 }else if(p.Rules){node(box,'p',t('Совет по приоритету, не разрешение на действие. Сверьте ID и хеш.','Priority advice only. Verify rule IDs and digest. No action authorization.'));node(box,'pre',p.Rules.join(' · ')+' · '+p.Input)}
  else if(lab(p.Kind)){node(box,'p',t('Проверьте хеш манифеста на локальном брокере. Отдельное разрешение требуется для отката. Результат сообщает устройство.','Match the manifest on the local broker. Rollback needs separate approval. Read-back is device reported.'));node(box,'pre',p.Input)}
  else if(p.Input){node(box,'small',t('SHA-256 локальной выгрузки · актуальность не подтверждена','Export SHA-256 · freshness unverified'));node(box,'pre',p.Input)}
  for(const [key,value] of [[t('Проект','Project'),p.Project],[t('Инициатор','Requester'),p.Owner],[t('Согласующий','Approver'),p.Reviewer],[t('Устройство','Device'),p.Device],['SHA‑256',j.Digest]]){
    node(box,'small',key);node(box,'pre',value)
  }
  if(j.Result){
  if(lab(p.Kind))node(box,'p',t('Отпечаток повторно прочитанного состояния. Сравните с локальным журналом.','Read-back fingerprint. Compare with the local journal.'))
  node(box,'pre',j.Result)
 }
 }
 async function reviews(){
  const data=await api('inbox')
  inbox.replaceChildren()
  node(inbox,'h2',t('Согласования','Approvals'))
  node(inbox,'p',t('Передайте свой ID владельцу проекта для назначения согласующим. Роль не даёт доступа к истории.','Share your ID with a project owner to become their approver. No report access is granted.'))
  node(inbox,'pre',data.id)
  action(inbox,t('Обновить запросы','Refresh requests'),reviews,'','inbox')
  if(!data.requests.length)node(inbox,'p',t('Нет ожидающих запросов','No pending requests'))
  for(const r of data.requests){
   const b=node(inbox,'article');preview(b,r.job)
   action(b,t('Одобрить эту проверку','Approve this check'),async()=>{
    if(!confirm(t('Вы сверили ключ и хеш плана с владельцем?','Did you verify the key and plan hash with the owner?')))return
    await api('approve',{project:r.project,digest:r.job.Digest});await reviews()
   },'primary')
  }
 }
 node(inbox,'h2',t('Для согласующего','For approvers'))
 action(inbox,t('Мой ID и запросы','My ID and requests'),reviews,'','inbox')
 node(control,'h2',t('Постоянное подключение','Persistent connection'))
 node(control,'p',t('Один узел на проект, привязка на 7 дней. Сервер не запускает команды. Проверки требуют согласования второго аккаунта. Изменения LAB ограничены одноразовым локальным состоянием Terraform или OpenTofu.','One device per project for 7 days. The server runs no commands. A second account approves checks. LAB changes are restricted to disposable local Terraform or OpenTofu state.'))
 if(!project){
  action(control,t('Создать или выбрать проект','Create or select a project'),()=>go('projects'))
  return
 }
 const setup=node(control,'details')
 node(setup,'summary',t('1. Скачать и проверить runner','1. Download and verify runner'))
 node(setup,'p',t('Скачайте свой файл вручную. До запуска сравните SHA-256 с журналом CI. Подпись издателя отсутствует.','Download your file manually. Match SHA-256 with CI before running. No publisher signature.'))
 const base='/runner/9f76515bedc401150c3b993cd49bf5ccd7797b62/'
 const manifest=`cf364fb8eaa0ddcbbbf40d276120a38b192461a96ac46209f876f87b19997d2c  od-runner-darwin-amd64
6767867002616e088947f0a14f09ba617895b28be085e90631115bd79298942b  od-runner-darwin-arm64
7a7a51373ff4768328baa2ed0d37c190d4118b71f4153043830d83a1e6f1b88f  od-runner-linux-amd64
6e2434fa1a4cdebd655571f91c6acc9dddd7a7e3af06a5567e3e971cec3eb0c6  od-runner-linux-arm64
7e17324c27a7f17773866d58e38435e8e3af5c8de2f62f34db22ba9688ef3d89  od-runner-windows-amd64.exe
b2c34d8abdb2bd4d8150e51ea76b9740822614d319304df8c78c9abf6cbc6092  od-runner-windows-arm64.exe`
 const links=node(setup,'div')
 links.id='runner-download'
 for(const entry of manifest.split('\n')){
  const [hash,name]=entry.split('  ')
  const a=node(links,'a',name+' ↓')
  a.href=base+name
  a.download=name
  node(links,'pre',hash)
 }
 node(setup,'a','SHA256SUMS ↓').href=base+'SHA256SUMS'
 node(setup,'a',t(' · Журнал CI ↗',' · CI log ↗')).href='https://github.com/sugarisbad/OpenDevOps/actions/runs/52113172384/job/161140639871'
 node(setup,'pre',`Windows · Get-FileHash .\\od-runner-windows-amd64.exe -Algorithm SHA256
Linux · sha256sum od-runner-linux-amd64
macOS · shasum -a 256 od-runner-darwin-arm64`)
 node(setup,'p',t('Выберите файл своей архитектуры, переименуйте в od-runner (.exe для Windows). В Linux/macOS выполните chmod +x ./od-runner. Используйте системное хранилище ключей.','Select your architecture, rename to od-runner (.exe on Windows). On Linux/macOS run chmod +x ./od-runner. Use your OS keyring.'))
 node(control,'pre','./od-runner enroll\n./od-runner run')
 const watch=node(control,'details')
 node(watch,'summary',t('2. Свои цели Kubernetes · только чтение','2. Your Kubernetes targets · read only'))
 node(watch,'p',t('Остановите run. Укажите текущий контекст, точный HTTPS IPv4 и до восьми целей. Пример для локального стенда. Используйте доверенный kubeconfig с отдельным сертификатом и правом get на эти Deployment. Не сохраняйте и не отправляйте вывод kubectl.','Stop run. Set the current context, exact HTTPS IPv4 and up to eight targets. Local lab example. Use a trusted kubeconfig with a dedicated certificate and get on these Deployments. Never store or share kubectl output.'))
 node(watch,'pre','kubectl config view --minify --flatten --raw -o json | ./od-runner watch kind-odlab https://127.0.0.1:6443 shop=team-a/storefront')
 node(watch,'p',t('Локально проверяется UID. На сервер уходят псевдоним и временный отпечаток, после согласования — только счётчики или статус отказа. Назначьте проверяющего, обновите через 20 секунд. После перезапуска нужен новый план.','UID stays local. Only alias and temporary fingerprint are advertised. Approved checks return counts or failure status. Assign an approver and refresh after 20 seconds. Restart requires a new plan.'))
 node(control,'p',t('Для проверки памяти в Linux укажите run --memory. Сверьте ID проекта и открытый ключ из терминала перед согласованием.','For memory checks on Linux use run --memory. Verify the project ID and public key from the terminal before approving.'))
 node(control,'pre',project)
 const more=node(control,'details')
 node(more,'summary',t('3. Другие цели и отчёты · только чтение','3. Other targets and reports · read only'))
 node(more,'p',t('Остановите run. Выберите одну команду для своего узла. Замените примеры локально, затем обновите список и запросите согласование. Псевдоним виден проверяющему.','Stop run. Choose one command for your node, replace examples locally, refresh and request approval. Reviewers see the alias.'))
 const modes=[
 ['Helm', 'kubectl config view --minify --flatten --raw -o json | ./od-runner watch kind-odlab https://127.0.0.1:6443 chart=od-lab/web@1',t('Метаданные одной ревизии Helm 3. Нужен get для конкретного Secret. Статус ревизии не гарантирует готовность сервиса.','Helm 3 revision metadata. Requires get on one specific Secret. Revision status does not establish service readiness.')],
 ['Docker Compose','./od-runner local compose shop storefront --allow-local-docker',t('Linux. Только ps через локальный Docker. Доступ к сокету даёт широкие права. Не выдавайте новые привилегии.','Linux. Only ps via local Docker. Socket access grants broad rights. Do not elevate privileges.')],
 ['systemd','./od-runner local systemd web nginx.service',t('Linux, одна служба без масок.','Linux, one exact unit without wildcards.')],
 ...['terraform','opentofu','ansible','ci'].map(k=>[title[k],'./od-runner local '+k+' report < report.json',t('Готовый JSON до 1 МиБ через stdin (bash или cmd.exe). Снимок на момент загрузки, актуальность не проверена.','Existing JSON under 1 MiB via stdin (bash or cmd.exe). Frozen at import, freshness unverified.')]),
 ['GitHub Actions · preview','./od-runner local github build OWNER/REPO/RUN_ID/COMMIT_SHA',t('Токен OD_GITHUB_READ_TOKEN только на узле. Укажите полный SHA из 40 символов.','Keep OD_GITHUB_READ_TOKEN on the node. Use the full 40-character commit SHA.')],
 ['Yandex Managed Kubernetes · preview','./od-runner local yc cluster FOLDER_ID/CLUSTER_ID',t('OPENDEVOPS_YC_IAM только на узле. Проверяется принадлежность к каталогу.','Keep OPENDEVOPS_YC_IAM on the node. Folder ownership is checked.')]
 ]
 const mode=field(more,t('Источник','Source'),'select','local-source')
 modes.forEach(([label],i)=>mode.add(new Option(label,String(i))))
 const desc=node(more,'p'),example=node(more,'pre')
 mode.onchange=()=>{const [,cmd,help]=modes[Number(mode.value)];desc.textContent=help;example.textContent=cmd}
 mode.onchange()
 node(more,'a',t('Другие интеграции и изолированные стенды · self-hosted ↗','Other integrations and isolated labs · self-hosted ↗')).href='https://github.com/sugarisbad/OpenDevOps/blob/develop/console-workspace/docs/platform.md'
 const guide=node(control,'details')
 node(guide,'summary',t('Подключение и ограничения LAB','Setup and LAB limits'))
 node(guide,'p',t('Используйте ветку develop/console-workspace. На узле нужна системная связка ключей. Сверьте ID проекта и открытый ключ. Назначьте согласующего по ID из его кабинета. Перед запуском AI или LAB остановите обычный опрос.','Use develop/console-workspace with the OS keyring. Match project ID and public key. Assign the second account using its reviewer ID. Stop normal polling before AI or LAB.'))
 node(guide,'p',t('Windows: однократный тест встроенного ресурса, без внешнего провайдера. Linux: изолированный брокер и закрытые каналы. Согласуйте каждый хеш отдельно, включая откат. Если связь потеряна, проверьте состояние на узле перед повтором.','Windows: one disposable built-in resource, no external provider. Linux: isolated broker with private pipes. Approve each digest separately, including rollback. Inspect local state before retrying after a disconnect.'))
 node(guide,'pre','Windows · python scripts/native_lab.py\nLinux · python3 scripts/device_bridge.py')
 node(guide,'a',t('Инструкция по сборке и запуску ↗','Build and run guide ↗')).href='https://github.com/sugarisbad/OpenDevOps/blob/develop/console-workspace/docs/public-coverage.md'
 node(control,'pre','Linux · ./od-runner run --collect=deployment')
 const row=node(control,'div','','row')
 action(row,t('Код подключения','Pair device'),async()=>{
  if(!confirm(t('Новый код отключит предыдущее устройство и отменит активный план. Продолжить?','A new code revokes the existing device and cancels any current plan. Continue?')))return
  const {code}=await api('pair',{project});status.replaceChildren()
  const b=node(status,'article')
  node(b,'p',t('Одноразовый код на 10 минут. Введите его только в od-runner enroll.','Single-use code for 10 minutes. Enter only into od-runner enroll.'))
  const v=node(b,'pre',code);setTimeout(()=>{v.textContent=''},600000)
 },'primary','pair')
 action(row,t('Обновить статус','Refresh status'),refresh,'','device')
 async function refresh(){
  const r=await api('device',{project})
  status.replaceChildren()
  const b=node(status,'article')
  if(r.empty){node(b,'p',t('Нет подключения','No linked device'));return}
  node(b,'h2',r.active?t('Ключ действителен','Valid credential'):t('Нет активного ключа','No active credential'))
  node(b,'p',t('Последний контакт · ','Last contact · ')+(r.seen?new Date(r.seen*1000).toLocaleString():'—'))
  node(b,'p',t('Срок · ','Expires · ')+new Date(r.expires*1000).toLocaleString())
  node(b,'pre',r.key)
  action(b,t('Отозвать подключение','Revoke connection'),async()=>{
   if(confirm(t('Отключить устройство и отменить план?','Disconnect and cancel the plan?'))){await api('disconnect',{project});await refresh()}
  },'danger','disconnect')
  if(r.active){
   const actor=field(b,t('ID согласующего','Approver ID'),'text','reviewer')
   actor.value=r.reviewer
   action(b,t('Назначить согласующего','Assign approver'),async()=>{
    if(r.reviewer&&!confirm(t('Сбросить текущий план?','Reset current plan?')))return
    await api('assign',{project,reviewer:actor.value.trim()});await refresh()
   },'','assign')
   if(r.job.Targets?.length){
    const fresh=Date.now()/1000-r.job.Advertised<60
    node(b,'h2',fresh?t('Цели на устройстве','Device targets'):t('Нет свежей связи','Contact stale'))
    for(const x of r.job.Targets){
     node(b,'p',(title[x.Kind||'deployment']||x.Kind)+' · '+x.Alias)
     node(b,'pre',x.ID)
     if(fresh&&r.reviewer&&!['approved','planned','running'].includes(r.job.State))
      action(b,t('Запросить проверку ','Request check ')+x.Alias,async()=>{await api('plan',{project,kind:'watch-'+(x.Kind||'deployment'),digest:x.ID});await refresh()},'primary','watch-'+x.Alias)
    }
   }
   if((!r.job.Targets?.length||Date.now()/1000-r.job.Advertised>=60)&&r.reviewer&&!['approved','planned','running'].includes(r.job.State)){
    const k=field(b,t('Новая проверка','New check'),'select','device-kind')
    for(const key in title)k.add(new Option(title[key],key))
    const panel=node(b,'div')
    const hint=node(panel,'p',t('Локальный экспорт JSON до 1 МиБ. В терминале передайте данные через stdin. На сервер попадут только хеш и счётчики.','Local JSON export up to 1 MiB. Pipe into stdin. Only the hash and counters leave your machine.'))
    const standard=hint.textContent;const cmd=node(panel,'pre')
    const hash=field(panel,'SHA-256','text','input-hash')
    k.onchange=()=>{panel.hidden=['platform','memory'].includes(k.value);hash.value='';hint.textContent=lab(k.value)?t('Только одноразовый стенд. Сверьте хеш из локального брокера и независимо согласуйте. После выдачи задания отмена не прерывает локальную операцию.','Disposable lab only. Verify the local broker hash and approve independently. Cancellation cannot stop work after dispatch.'):standard;cmd.textContent=lab(k.value)?(k.value.startsWith('terraform-')?'Windows · python scripts/native_lab.py\nLinux · python3 scripts/device_bridge.py':'Linux · python3 scripts/device_bridge.py'):'./od-runner run --stdin='+k.value}
    k.onchange()
    action(b,t('Подготовить план','Prepare plan'),async()=>{const digest=hash.value.trim();if(!panel.hidden&&!/^[a-f0-9]{64}$/.test(digest))throw Error(t('Проверьте SHA-256','Check SHA-256'));await api('plan',{project,kind:k.value,digest});await refresh()},'primary','plan')
   }
  }
  if(r.job.State){
   const p=node(status,'article');preview(p,r.job)
   if(['approved','planned','running'].includes(r.job.State))action(p,t('Отменить','Cancel'),async()=>{await api('cancel',{project,digest:r.job.Digest});await refresh()},'danger')
  }
  const audit=node(status,'article');node(audit,'h2',t('Журнал проекта','Project audit'))
  for(const e of r.events){
   const d=node(audit,'details')
   node(d,'summary',e.event+' · '+new Date(e.at).toLocaleString())
   node(d,'pre',e.actor+'\n'+e.manifest)
  }
 }
 main.insertBefore(status,inbox)
}
function advisorPage(){
 const scope=project
 const box=node(main,'article')
 if(!scope){action(box,t('Выбрать проект','Choose project'),()=>go('projects'));return}
 const show=async(op='advice',params={})=>{
  const data=await api(op,{project:scope,...params})
  if(!box.isConnected||scope!==project)return
  box.replaceChildren()
  node(box,'h2',t('Приоритет замечаний Git diff','Rank Git diff findings'))
  node(box,'p',t('Правила работают всегда. Модель может предложить одно замечание из последней проверки. Никаких изменений или передачи исходного текста.','Rules always run. A model can suggest one finding from the last review. No changes or source text transfer.'))
  const provider=field(box,t('Режим проекта','Project mode'),'select','model-provider')
  for(const [v,title] of Object.entries({rules:t('Только правила','Rules only'),qwen:'Qwen 2.5 · localhost',gigachat:'GigaChat 2 · preview',yandexgpt:'YandexGPT · preview'}))provider.add(new Option(title,v))
  provider.value=data.provider
  action(box,t('Сохранить режим','Save mode'),()=>show('configure',{kind:provider.value}),'','model-save')
  node(box,'p',t('Последняя проверка','Latest review')+' · '+(data.rules.join(' · ')||t('нет замечаний','no findings')))
  action(box,t('Проверить Git diff','Review Git diff'),()=>{kind='review';go('checks')})
  if(data.provider!=='rules'&&!data.digest)node(box,'p',t('Для ранжирования требуется от 2 до 10 разных правил.','Ranking needs 2–10 distinct rule IDs.'))
  if(data.digest){
   const remote=data.provider!=='qwen'
   node(box,'p',remote?t('Внешний API может быть платным. Передаются только ID и встроенные названия правил. Ключи задаются на узле.','Hosted API may incur charges. Only rule IDs and built-in titles are shared. Credentials stay on the device.'):t('На узле нужен локальный сервер модели на 127.0.0.1:18089, alias od-pilot.','Start the model locally on 127.0.0.1:18089 with alias od-pilot.'))
   node(box,'pre',data.digest)
   const check=field(box,remote?t('Разрешаю передачу ID провайдеру для одного запроса','Share rule IDs with the provider once'):t('Разрешаю локальный анализ','Allow local ranking'),'checkbox','model-consent')
   const plan=action(box,t('Запросить согласование','Request approval'),async()=>{
    if(!check.checked)return
    await api('plan',{project:scope,kind:'ai-'+data.provider,digest:data.digest});go('devices')
   },'primary','model-plan')
   plan.disabled=true;check.onchange=()=>{plan.disabled=!check.checked}
   node(box,'p',t('Нужны подключённый узел и согласующий. После одобрения остановите обычный опрос и запустите на узле одну команду. Результат в разделе агентов.','Pair a device and assign an approver. Stop regular polling before approval. Run once on the device after approval. Check Agents for the result.'))
   node(box,'pre',(remote?'OD_AI_PROJECT='+scope+' ':'')+'./od-runner rank '+data.provider+' '+data.digest+(remote?' --share-ids':''))
  }
  node(box,'h2',t('Память проекта','Project memory')+' · '+data.memory.length+'/10')
  node(box,'p',t('Сохраняются только ID правил по запросу владельца. Отдельно от истории. Прошлые наблюдения не дают разрешений.','Owner saves rule IDs explicitly. Separate from history. Past observations never grant permission.'))
  if(data.rules.length&&data.rules.length<=10)action(box,t('Запомнить проверку','Save observation'),()=>show('remember'),'','remember')
  if(data.memory.length){
   action(box,t('Экспорт JSON','Export JSON'),()=>download(data.memory),'','memory-export')
   action(box,t('Очистить память','Delete memory'),()=>{if(confirm(t('Удалить все наблюдения проекта?','Delete all project observations?')))return show('forget')},'danger','forget')
   for(const v of data.memory)node(box,'p',new Date(v.observed).toLocaleString()+' · '+v.rules.join(' · '))
  }
 }
 show().catch(()=>note(t('Не удалось загрузить настройки','Unable to load preferences'),true))
}
