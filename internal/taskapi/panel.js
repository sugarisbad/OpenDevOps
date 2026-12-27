(()=>{
"use strict"
const $=id=>document.getElementById(id)
let ru=navigator.language.startsWith('ru'),key='',project='',boot='',controller,version=0,records={}
const t=(en,local)=>ru?local:en
let federation='',passwordMode=false,inviteOnly=true
let confirmation=/^#confirm=[a-f0-9]{64}$/.test(location.hash)?location.hash.slice(9):''
if(confirmation)history.replaceState(null,'','/')
async function account(action){
 const body=action==='confirm'?{action,token:confirmation,password:$('pw').value}:{action,email:$('mail').value,...(action==='login'?{password:$('pw').value}:{})}
 $('pw').value=''
 $('feedback').textContent='…'
 try{
 const r=await fetch('/account',{method:'POST',headers:{'Content-Type':'application/json','X-OD-Intent':'account'},body:JSON.stringify(body),credentials:'same-origin',redirect:'error',signal:AbortSignal.timeout(12000)})
 if(!r.ok)throw Error()
 if(action==='login'||action==='confirm'){location.replace('/');return}
 $('feedback').textContent=t('If eligible, check email. Links expire in 15 minutes.','Если запрос допустим, проверьте почту. Ссылка действует 15 минут.')
 }catch{$('feedback').textContent=t('Request denied. Check access, link or retry later.','Отказ. Проверьте доступ, ссылку или повторите позже.')}
}
$('signin').onclick=()=>account(confirmation?'confirm':'login')
$('register').onclick=()=>account('register')
$('recover').onclick=()=>account('reset')
function labels(){
 $('pwlabel').textContent=confirmation?t('New password (15+ characters)','Новый пароль (от 15 символов)'):t('Password','Пароль')
 $('signin').textContent=confirmation?t('Set password','Задать пароль'):t('Sign in','Войти')
 $('register').textContent=inviteOnly?t('Accept invitation / resend','Принять приглашение / повторить'):t('Register / resend','Регистрация / повторное письмо')
 $('recover').textContent=t('Reset password','Восстановить пароль')
 $('sso').textContent=t('Sign in with SSO','Войти через SSO')
 $('endAll').textContent=t('End all project sessions','Завершить все сеансы проекта')
 document.documentElement.lang=ru?'ru':'en'
 for(const [id,en,local] of [
 ['ai','Local AI · priority','Локальный ИИ · приоритет'],['lang','RU','EN'],['title','Project workspace','Рабочая область проекта'],['hint','Self-hosted · Sign in with a project identity. Never enter cloud or runner credentials.','Собственный сервер · Войдите в проект. Не вводите ключи облака или исполнителя.'],
 ['pl','Project','Проект'],['tl','Task access token','Токен доступа к задачам'],['connect','Connect','Подключиться'],['disconnect','Disconnect','Отключиться'],['submit','Queue review','Поставить в очередь'],['reload','Refresh','Обновить'],['history','Task history','История задач'],['audit','Activity','Журнал']])$(id).textContent=t(en,local)
 render()
}
// Compare the exact local bytes. Never upload a document or echo arbitrary values.
async function hashBytes(bytes){
 const digest=await crypto.subtle.digest('SHA-256',bytes)
 return Array.from(new Uint8Array(digest),n=>n.toString(16).padStart(2,'0')).join('')
}
function parseEvidence(bytes){
 const raw=new TextDecoder('utf-8',{fatal:true}).decode(bytes)
 const stack=[]
 // Reject duplicate keys (including escaped and case variants) before JSON.parse
 // can collapse them. JSON.parse is still responsible for the syntax check.
 for(const token of raw.matchAll(/"(?:[^"\\]|\\.)*"|[{}\[\]]/g)){
  const s=token[0]
  if(s==='{'||s==='['){
   if(stack.length>=80)throw Error()
   stack.push(new Set())
  }else if(s==='}'||s===']')stack.pop()
  else{
   let end=token.index+s.length
   while(/\s/.test(raw[end]||''))end++
   if(raw[end]!==':')continue
   const name=JSON.parse(s),key=name.toLowerCase(),keys=stack.at(-1)
   if(name!==key&&['plan','baseline','resource_changes','resource_drift','change','actions','complete','errored','deferred_changes','before_sensitive','after_sensitive','after_unknown'].includes(key))throw Error()
   if(!keys||keys.has(key))throw Error()
   keys.add(key)
  }
 }
 return JSON.parse(raw)
}
function evidenceSummary(kind,doc){
 const lines=[]
 if(kind==='triage'){
  if(!Array.isArray(doc)||doc.length<2||doc.length>10||!doc.every(v=>typeof v==='string'&&/^[A-Z]{2,8}[0-9]{3}$/.test(v)))throw Error()
  return doc.join(' / ')
 }
 if(kind==='ansible'){
  const stats=Object.values(doc.check.stats)
  if(!stats.length||stats.length>1024)throw Error()
  for(const key of ['ok','changed','failures','unreachable']){
   if(stats.some(r=>!Number.isSafeInteger(r[key])||r[key]<0||r[key]>100000))throw Error()
   lines.push(key+' = '+stats.reduce((n,r)=>n+r[key],0))
  }
  return lines.join('\n')
 }
 if(!['iac','iac-plan'].includes(kind))throw Error()
 if(kind==='iac-plan'&&doc.kind==='Deployment')return t('Deployment render, manual review only','Рендер Deployment, требуется ручная проверка')
 const numeric=new Set(['replicas','desired_size','min_size','max_size','port','byte_length'])
 const allowed=new Set(['create','update','delete','read','no-op','forget'])
 const plans=Object.hasOwn(doc,'plan')?[['plan',doc.plan],...(Object.hasOwn(doc,'baseline')?[['baseline',doc.baseline]]:[])]:[['plan',doc]]
 for(const [name,plan] of plans){
  if(!Array.isArray(plan.resource_changes)||!/^1\.\d+$/.test(plan.format_version)||plan.errored||plan.complete===false||plan.deferred_changes?.length)throw Error()
  for(const group of ['resource_changes','resource_drift']){
   const rows=plan[group]??[]
   if(!Array.isArray(rows)||rows.length>128)throw Error()
   lines.push(name+'.'+group+' = '+rows.length)
   rows.forEach(({change},i)=>{
    if(!Array.isArray(change.actions)||!change.actions.length||change.actions.length>2||!change.actions.every(a=>allowed.has(a)))throw Error()
    lines.push('['+i+'] '+change.actions.join(' -> '))
    const before=change.before??{},after=change.after??{}
    if(typeof before!=='object'||typeof after!=='object')throw Error()
    const fields=new Set([...Object.keys(before),...Object.keys(after)])
    if(fields.size>256)throw Error()
    let masked=0
    for(const k of fields){
     const a=before[k],b=after[k]
     if(JSON.stringify(a)===JSON.stringify(b))continue
     const valid=v=>v===undefined||(Number.isSafeInteger(v)&&v>=0&&v<=1000000)
     const hidden=[change.before_sensitive,change.after_sensitive,change.after_unknown].some(v=>v===true||v?.[k])
     if(!numeric.has(k)||hidden||!valid(a)||!valid(b)){masked++;continue}
     lines.push('  '+k+'  '+(a??'-')+' -> '+(b??'-'))
    }
    if(masked)lines.push('  '+t('masked changes','Скрытые изменения')+' = '+masked)
    if(change.after_unknown===true||Object.keys(change.after_unknown||{}).length)lines.push('  '+t('unknown values','Есть неизвестные значения'))
   })
  }
 }
 return lines.join('\n')
}
function approvalControls(line,row){
 const session=version,scope=project
 const file=document.createElement('input')
 file.type='file'
 file.accept='.json,application/json'
 const label=document.createElement('label')
 label.textContent=t('Review local evidence. Names and sensitive values are hidden.','Проверьте локальный файл. Имена и чувствительные значения скрыты.')
 label.append(file)
 line.append(label)
 const scoped=row.action==='iac-plan'
 function field(title,size){
  const el=document.createElement('input')
  el.placeholder=title
  el.autocomplete='off'
  el.spellcheck=false
  el.maxLength=size
  line.append(el)
  return el
 }
 const target=scoped?field(t('Target alias','Цель'),32):null
 const state=scoped?field(t('State SHA-256','SHA-256 состояния'),64):null
 const verify=field(t('Independent fingerprint','Проверочный SHA-256'),64)
 verify.className='verify'
 const preview=document.createElement('pre')
 preview.className='evidence'
 const approve=document.createElement('button')
 approve.className='approve'
 approve.disabled=true
 approve.textContent=t('Approve for 60 seconds','Согласовать на 60 секунд')
 line.append(preview,approve)
 let generation=0
 async function check(send){
  const id=++generation
  approve.disabled=true
  preview.textContent=''
  const chosen=file.files[0]
  if(!chosen)return
  const current=()=>id===generation&&session===version&&line.isConnected&&file.files[0]===chosen
  try{
   if(!chosen.size||chosen.size>2097152)throw Error()
   const bytes=await chosen.arrayBuffer()
   let hash=await hashBytes(bytes)
   if(scoped){
    if(!/^[a-z][a-z0-9-]{0,31}$/.test(target.value)||!/^[a-f0-9]{64}$/.test(state.value))throw Error()
    hash=await hashBytes(new TextEncoder().encode(['iac-plan-v1',scope,target.value,state.value,hash].join('/')))
   }
   if(!current())return
   if(hash!==row.input||Date.parse(row.deadline)<=Date.now())throw Error()
   preview.textContent=evidenceSummary(row.action,parseEvidence(bytes))
   if(verify.value.trim().toLowerCase()!==hash)return
   if(!send){approve.disabled=false;return}
   await post('approve',[row.id,row.action,row.proof?.binding||hash,row.actor])
   if(session!==version)return
   await refresh()
   if(session===version)perform(()=>watch(row.id))
  }catch{
   if(send&&current()){try{await refresh();return}catch{}}
   if(current())preview.textContent=t('Evidence mismatch, expiry or unsupported input. Refresh before retrying.','Файл не совпадает, истёк срок или формат не поддерживается. Обновите данные.')
  }
 }
 file.onchange=()=>check(false)
 for(const el of [target,state,verify])if(el)el.oninput=()=>check(false)
 approve.onclick=()=>{if(!approve.disabled)check(true)}
}
let pendingOnly=false, card=null
function navigate(id){
 for(const b of $('sections').querySelectorAll('button')){
  if(b.id===id)b.setAttribute('aria-current','page')
  else b.removeAttribute('aria-current')
 }
}
function drawCard(){
 const box=$('visual')
 box.replaceChildren()
 box.hidden=!card
 if(!card)return
 const add=(tag,text)=>{
  const el=document.createElement(tag)
  el.textContent=text
  box.append(el)
 }
 const r=card.data
 if(card.op==='investigate'){
  add('small',t('Investigation · server files','Расследование · файлы сервера'))
  add('p',[project,r.environment,r.target,r.checked_at].filter(Boolean).join(' / '))
  add('p',[r.input_present?'incident.log':'—',r.followup_present?'followup.log':'—'].join(' → '))
  if(!r.input_present){
   add('p',t('No readable incident.log in this project. Check the source before retrying.','В проекте нет доступного incident.log. Проверьте источник.'))
   return
  }
  if(r.review?.model)add('p',[t('Advisory only','Только рекомендация'),r.review.model.provider||t('Rules','Правила'),r.review.model.state,r.review.rule||'—'].join(' · '))
  showInvestigation(box,r,(local,en)=>t(en,local),true)
  const again=document.createElement('button')
  again.id='recheck'
  again.textContent=t('Recheck both sources','Проверить оба источника снова')
  again.onclick=()=>$('inspect').click()
  box.append(again)
 }else{
  add('small',t('SRE · recorded checks','SRE · сохранённые проверки'))
  add('h3',r.state)
  if(r.current)add('p',[t('Current snapshot · read only','Текущий снимок · только чтение'),r.current.at,r.current.state,r.current.http?"HTTP "+r.current.http:"",(r.current.sources||[]).join(', '),t('Correlated','Связано')+' '+r.current.correlated,r.current.proposal].filter(Boolean).join(' · '))
  const p=r.policy
  if(p)add('p',[p.Environment,p.Namespace,p.Workload,p.Incident,p.Severity].filter(Boolean).join(' / '))
  if(!r.history?.length)add('p',t('No samples. Health unknown.','Нет наблюдений. Состояние неизвестно.'))
  for(const item of (r.history||[]).slice(-5).reverse()){
   add('p',[item.at,item.state,item.proposal,(item.sources||[]).join(' + ')].filter(Boolean).join(' · '))
  }
 }
}
let roster
async function manage(args){
 const v=version
 if(args)await post('manage',args)
 const next=await post('manage',[])
 if(v!==version)return
 roster=next
 drawMembers()
 $('ack').textContent=args?t('Saved','Сохранено'):''
}
function drawMembers(){
 $('access').hidden=!(passwordMode&&records.role==='admin'&&roster)
 $('peers').replaceChildren()
 $('roster').replaceChildren()
 if($('access').hidden)return
 $('boundary').textContent=roster.scope
 for(const [name,url] of Object.entries(roster.peers||{})){
 const peer=document.createElement('button')
 peer.textContent=t('Switch project','Сменить проект')+' · '+name+' · '+url
 peer.onclick=()=>perform(async()=>{
 if(!confirm(t('Sign out and open','Выйти и открыть')+' '+name+' · '+url+'?'))return
 await post('logout',[])
 reset()
 location.assign(url+'/')
 })
 $('peers').append(peer)
 }
 $('suspend').textContent=roster.paused?t('Resume access','Возобновить доступ'):t('Pause access','Приостановить доступ')
 $('invite').textContent=t('Allow registration for 24 hours','Разрешить регистрацию на сутки')
 for(const m of roster.members){
 const row=document.createElement('article')
 row.textContent=m.Email+' · '+m.Actor+' · '+(m.Allowed?m.Role:t('disabled','отключён'))
 if(m.Role!=='admin'){
 const roles=document.createElement('select')
 roles.setAttribute('aria-label',m.Email)
 for(const [role,label] of [['deny','Отключить'],['viewer','Наблюдатель'],['operator','Оператор'],['approver','Согласующий']])roles.add(new Option(t(role,label),role))
 roles.value=m.Allowed?m.Role:'deny'
 const save=document.createElement('button')
 save.textContent=t('Apply','Применить')
 save.onclick=()=>{if(confirm(m.Email+' → '+roles.value))perform(()=>manage(['member',m.Actor,roles.value,String(m.Epoch)]))}
 row.append(roles,save)
 }
 $('roster').append(row)
 }
}
$('invite').onclick=()=>perform(async()=>{
 await manage(['invite',$('inviteMail').value.trim().toLowerCase(),'','0'])
 $('inviteMail').value=''
})
$('suspend').onclick=()=>{if(confirm($('suspend').textContent+' · '+roster.scope+'?'))perform(()=>manage(['scope',roster.scope,roster.paused?'resume':'pause',String(roster.generation)]))}
$('migrate').onclick=()=>perform(async()=>{
 const preview=await post('import',[])
 if(!preview.count){$('status').textContent=t('Nothing to import','Нет новых записей');return}
 if(confirm(t('Import advisory records','Импортировать архивные записи')+' · '+preview.count+' · '+preview.binding)){
 const result=await post('import',[preview.binding])
 $('status').textContent=t('Imported','Импортировано')+' · '+result.count
 }
})
$('propose').onclick=()=>perform(async()=>{
 const v=version,file=$('labFile').files[0]
 let args
 if(file&&file.size<=1024){try{args=JSON.parse(await file.text())}catch{}}
 if(v!==version)return
 const adapter=$('adapter').value
 const uuid=/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/
 const revision=/^[1-9][0-9]{0,19}$/
 const hash=/^[a-f0-9]{64}$/
 if(!Array.isArray(args)||!args.every(x=>typeof x==='string')||args.length!==(adapter==='kubernetes'?6:10)||
 !(adapter==='ssh'?args[0]==='inspect':['repair','rollback'].includes(args[0]))||
 !uuid.test(args[1])||!uuid.test(args[2])||!revision.test(args[3])||!hash.test(args[4])||!/^[a-f0-9]{32}$/.test(args[5])||
 (args.length===10&&(args[6]!==adapter||!revision.test(args[7])||!hash.test(args[8])||!hash.test(args[9])))){
 $('status').textContent=t('Choose the matching adapter and its evidence JSON (up to 1 KiB).','Выберите нужный адаптер и его JSON доказательств до 1 КиБ.')
 return
 }
 if(!confirm(t('Request independent lab review','Запросить независимое согласование на стенде')+' · '+args.join(' / ')))return
 await post('lab-propose',args)
 $('labFile').value=''
 await refresh()
})
function workspace(){
 drawMembers()
 $('migrate').hidden=!records.workspace?.import
 $('migrate').textContent=t('Preview memory import','Предпросмотр импорта памяти')
 $('laboratory').hidden=!records.workspace?.lab
 $('labTitle').textContent=t('Disposable lab · evidence JSON','Одноразовый стенд · JSON доказательств')
 $('propose').textContent=t('Request review','На согласование')
 const scope=records.workspace
 const operator=records.role==='operator'
 const sources=operator&&scope?.sources===true
 $('assist').hidden=!(sources&&scope.models)
 $('modeTitle').textContent=t('Advisory review · next run only','Проверка гипотезы · на один запуск')
 $('shareText').textContent=t('Send rule IDs to this hosted provider once (preview, charges possible)','Однократно передать коды правил провайдеру (предварительная версия, возможна оплата)')
 $('saveText').textContent=t('Keep evidence in my history (32 entries, 30 days, pruned on access)','Сохранить доказательства в моей истории (32 записи, 30 дней, очистка при обращении)')
 $('saveBox').hidden=!scope?.memory
 const mode=$('mode'), selected=mode.value
 mode.replaceChildren(new Option(t('Rules','Правила'),'rules'))
 for(const [id,name] of Object.entries(scope?.models||{})){
 const hosted=['gigachat','yandexgpt'].includes(name)
 const opt=new Option((hosted?'Hosted · preview':t('Local','Локально'))+' / '+id+' / '+name,id)
 opt.dataset.hosted=String(hosted)
 mode.add(opt)
 }
 mode.value=Object.hasOwn(scope?.models||{},selected)?selected:'rules'
 mode.onchange=()=>{$('share').checked=false;$('shareBox').hidden=mode.selectedOptions[0]?.dataset.hosted!=='true'}
 $('shareBox').hidden=mode.selectedOptions[0]?.dataset.hosted!=='true'
 $('exportMemory').textContent=t('Export my history','Экспорт моей истории')
 $('eraseMemory').textContent=t('Clear my history','Очистить мою историю')
 $('inspect').textContent=t('Investigation','Расследование')
 $('sre').textContent=t('SRE status','Состояние SRE')
 $('inspect').hidden=$('sre').hidden=$('trace').hidden=$('report').hidden=!sources
 $('incidents').hidden=!(operator&&scope?.memory)
 $('pending').hidden=!['operator','approver'].includes(records.role)||!records.review
 $('pending').textContent=t('Approvals','Согласования')+' · '+(records.tasks||[]).filter(row=>row.state==='pending').length
 $('allTasks').textContent=t('Task history','История задач')
 $('activity').textContent=t('Audit','Аудит')
 $('history').textContent=pendingOnly?t('Awaiting independent approval','Ждут независимого согласования'):$('allTasks').textContent
 $('emptyTasks').textContent=(records.tasks||[]).some(row=>!pendingOnly||row.state==='pending')?'':t('No matching tasks.','Нет подходящих задач.')
 $('sourceHint').textContent=operator?(sources?
 t('Read project files on this server. Recheck after adding followup.log. No log uploads or public demo.','Чтение файлов проекта на сервере. После добавления followup.log повторите проверку. Исходные журналы остаются на сервере.'):
 t('Project sources unavailable. Check --build-root on the broker.','Источники проекта недоступны. Проверьте --build-root сервера.')):
 records.role==='approver'?t('Verify the fingerprint and exact change independently before approval.','Перед согласованием независимо проверьте отпечаток и точное изменение.'):t('Actions are limited by your role.','Доступные действия ограничены ролью.')
 $('queue').hidden=$('submit').hidden
 drawCard()
}
for(const [id,op] of [['inspect','investigate'],['sre','sre']]){
 $(id).onclick=()=>{
  if(reading)$('runRead').click()
  navigate(id)
  $('command').value=op
  $('runRead').click()
 }
}
for(const id of ['pending','allTasks','activity']){
 $(id).onclick=()=>perform(async()=>{
  const v=version
  await refresh()
  if(v!==version)return
  pendingOnly=id==='pending'
  navigate(id)
  render()
  $(id==='activity'?'audit':'history').focus()
 })
}

let expiry,deadline,reading,heartbeat
function expire(){
 reset()
 $('status').textContent=t('Access ended. Sign in again.','Доступ завершён. Войдите снова.')
}
function consoleLabels(){
 $('terminal').hidden=records.role!=='operator'
 $('commandLabel').textContent=t('Self-hosted · read-only commands','Собственный сервер · команды чтения')
 $('runRead').textContent=reading?t('Stop reading','Остановить чтение'):t('Read','Прочитать')
 $('lifetime').textContent=deadline?t('Session ends ','Сеанс до ')+new Date(deadline).toLocaleTimeString():''
}
$('command').onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();$('runRead').click()}}
$('runRead').onclick=()=>perform(async()=>{
 if(reading){reading.abort();reading=null;$('output').textContent='';consoleLabels();return}
 card=null;drawCard()
 const op=$('command').value.trim()
 $('command').value=''
 const dst=$('output')
 if(!['investigate','sre','history','trace','report','incidents'].includes(op)){
 dst.textContent=t('Allowed commands only','Только команды из списка')
 return
 }
 const v=version,ctrl=new AbortController()
 reading=ctrl;consoleLabels()
 dst.textContent=t('Reading project evidence…','Проверка данных проекта…')
 try{
 let args=[]
 if(op==='investigate'&&!$('assist').hidden){
 const hosted=!$('shareBox').hidden
 if(hosted&&!$('share').checked){dst.textContent=t('Confirm sharing rule IDs first.','Подтвердите передачу кодов правил.');$('share').focus();return}
 const id=$('mode').value
 args=[id,id==='rules'?'rules':hosted?'share-ids':'local',$('remember').checked?'remember':'discard']
 $('remember').checked=false;$('mode').selectedIndex=0;$('mode').onchange()
 }
 const result=await post(op,args,ctrl.signal)
 if(v!==version||reading!==ctrl)return
 if(op==='investigate'||op==='sre'){
   card={op,data:result}
   drawCard()
   $('visual').focus()
 }
 if(op==='sre'){
 const p=result.policy||{}
 dst.textContent=[t('Read-only SRE · local checks','SRE · локальные проверки без изменений'),result.state,
 [p.Environment,p.Namespace,p.Workload,p.Pod,p.Incident,p.Severity].join(' / '),
 t('Rounds · interval · cooldown (s)','Циклы · интервал · пауза (с)')+' '+[p.Rounds,p.IntervalSeconds,p.CooldownSeconds].join(' / '),
 ...(result.history||[]).slice(-15).reverse().map(e=>[e.at,e.state,e.proposal,t('Groups','Группы'),e.groups,t('Duplicates','Дубли'),e.duplicates,(e.sources||[]).join(' + ')].join(' '))].join('\n')
 return
 }
 if(op==='investigate'){
 const scope=[result.environment,result.target].filter(Boolean).join(' / ')||t('Target unknown','Цель неизвестна')
 const checked=result.review
 const summary=checked?.tool==='catalog'?t('Repeated signal','Повторный сигнал')+' · '+checked.rule+' · '+checked.title:t('No unique repeated signal','Нет единственного повторного сигнала')
 dst.textContent=[scope,summary,t('Offline rules','Локальные правила'),result.state,checked?.rule===result.priority?result.advice:null,result.next,...result.evidence?.slice(0,40).map(e=>e.source+' · '+e.rule+' · '+e.line)||[],...(result.journal||[]).map(e=>e.tool+' · '+e.result)].filter(Boolean).join('\n').slice(0,12000)
 return
 }
 const view=op==='history'?(result.tasks||[]).map(x=>[x.id,x.action,x.state]):result
 const text=JSON.stringify(view,null,2)
 dst.textContent=text.length>12000?t('Output too large. Use the dedicated view.','Слишком большой вывод. Откройте раздел отчёта.'):text
 }catch(error){if(v===version&&reading===ctrl){dst.textContent='';card=null;drawCard()}throw error}
 finally{if(reading===ctrl){reading=null;consoleLabels()}}
})
let trace,traceRequest
$('trace').onclick=()=>perform(async()=>{
 const v=version
 if(traceRequest){traceRequest.abort();traceRequest=null;drawReport();return}
 const request=new AbortController()
 traceRequest=request
 trace=null;drawReport()
 try{
 const data=await post('trace',[],request.signal)
 if(v===version&&traceRequest===request)trace=data
 }finally{
 if(traceRequest===request){traceRequest=null;drawReport();if(trace)$('chain').focus()}
 }
})
let observation
$('incidents').onclick=()=>perform(async()=>{
 const v=version
 $('past').hidden=true
 $('past').textContent=''
 const h=await post('incidents',[])
 if(v!==version||h.advisory_only!==true)return
 $('past').textContent=t('History only. No approval or current evidence.','Только история. Не даёт разрешений и не подтверждает текущее состояние.')+'\n'+JSON.stringify(h.records,null,2)
 $('past').hidden=false;$('past').focus()
 $('memoryActions').hidden=!records.workspace?.models||!h.records?.length
 $('exportMemory').onclick=()=>{
 if(v!==version)return
 const link=document.createElement('a')
 link.href=URL.createObjectURL(new Blob([JSON.stringify(h)],{type:'application/json'}))
 link.download='advisory-history.json';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),1000)
 }
 $('eraseMemory').onclick=()=>perform(async()=>{
 if(v!==version||!confirm(t('Delete your history in this project?','Удалить вашу историю в этом проекте?')))return
 await post('incidents',['delete',h.records.at(-1).id])
 if(v!==version)return
 $('past').textContent=t('History cleared','История очищена');clearOptions();workspace()
 })
})
for(const id of ['trace','report','incidents'])$(id).addEventListener('click',()=>navigate(id))
function drawReport(){
 consoleLabels()
 $('trace').hidden=records.role!=='operator'
 $('trace').textContent=traceRequest?t('Cancel trace','Отменить проверку'):t('Trace release','Проверить цепочку релиза')
 $('chain').hidden=!trace
 $('chain').textContent=trace?[t('Preview · offline export','Предпросмотр · локальная выгрузка'),trace.at,
 [trace.ci||'?', 'OCI',trace.cloud||'?', 'Deployment'].join(' → '),
 t('GitFlic / GitVerse require commit evidence. SourceCraft SHA unverified. YC / Selectel support cluster checks. VK Cloud / Cloud.ru / MWS / Timeweb inventory alone cannot prove deployment.','GitFlic / GitVerse требуют подтверждения коммита. SHA SourceCraft не подтверждён. YC / Selectel поддерживают проверку кластера. Инвентарь VK Cloud / Cloud.ru / MWS / Timeweb сам по себе не подтверждает развёртывание.'),
 trace.state==='consistent'?t('Evidence agrees','Данные согласуются'):trace.state==='conflict'?t('Conflicting evidence','Противоречие в данных'):t('Incomplete evidence','Недостаточно данных'),
 ...trace.checks.map(c=>c.source+' · '+c.state)].join('\n'):''
 $('incidents').textContent=t('Investigation history','История расследований')
 $('incidents').hidden=records.role!=='operator'
 $('report').textContent=t('Check rollout','Проверить релиз')
 $('report').hidden=records.role!=='operator'
 const o=observation
 $('result').hidden=!o
 if(!o){$('result').textContent='';return}
 const state=o.state==='ok'?t('Observed healthy','Проверено, сервис доступен'):o.state==='failed'?t('Rollout failed','Сбой релиза'):t('Incomplete evidence','Недостаточно данных')
 const rows=[state+' · '+o.reason+' · '+o.at,
  t('Target','Цель')+' '+(o.target||'—'),
  t('Signed build / local plan','Подписанная сборка / локальный план')+' · '+o.provenance,
  (o.commit||'—')+' #'+(o.run||'—'),
  t('Revision','Ревизия')+' '+(o.revision||'—')+' / '+(o.expected_revision||'—'),
  t('Ready','Готовы')+' '+o.ready+'/'+o.desired+' · '+t('Endpoints','Готовые адресаты')+' '+o.endpoints+' · HTTP '+(o.http||'—'),
  t('Restarts','Перезапуски')+' '+o.restarts]
 for(const [name,digest] of Object.entries(o.expected||{}))rows.push(t('Expected','Ожидается')+' '+name+' '+digest)
 for(const item of o.observed||[])rows.push(t('Observed','Получено')+' '+item.container+' '+item.digest+' '+(item.platform||''))
 if(o.trend){
 const v=o.trend
 rows.push('Prometheus '+[v.start,v.rollout,v.end].join(' / '))
 for(const x of [v.error_ratio,v.latency_seconds,v.restart_counter])rows.push(x.metric+' '+x.before+' -> '+x.after+' (delta '+x.delta+')')
 }
 rows.push(o.sources.join(' · '),t('Point-in-time check only. No changes.','Разовая проверка без изменений.'))
 $('result').textContent=rows.join('\n')
}
$('report').onclick=()=>perform(async()=>{
 const v=version
 $('report').disabled=true
 observation=null;drawReport()
 try{const value=await post('report',[]);if(v===version){observation=value;drawReport();$('result').focus()}}
 finally{$('report').disabled=false}
})
function render(){
 $('endAll').hidden=!(federation&&!passwordMode&&records.role==='admin')
 drawReport()
 const canSubmit=['operator','advisor','automation-iac'].includes(records.role)
 $('submit').hidden=$('action').hidden=!canSubmit
 for(const option of $('action').options){
   option.disabled=records.role==='advisor'?option.value!=='triage':records.role==='automation-iac'?option.value!=='iac':false
 }
 if(records.role==='advisor')$('action').value='triage'
 $('scoped').disabled=!records.review||records.role!=='operator'
 $('fingerprint').hidden=!canSubmit||!records.review
 workspace()
 $('tasks').replaceChildren()
 for(const row of [...(records.tasks||[])].reverse()){
 if(pendingOnly&&row.state!=='pending')continue
 const line=document.createElement('article')
 line.textContent=row.id.slice(0,8)+' · '+row.action+' · '+row.state+' · '+(row.priority||t('findings','сигналы')+' '+row.findings)
 if(row.action==='iac-plan'){
 const info=document.createElement('code')
 info.className='proof'
 const reasons={
 image_mismatch:t('Unsupported plan, extra container, volume or image mismatch','Неподдерживаемый план, лишний контейнер, том или неверный образ'),
 invalid_workload:t('Check workload policy','Проверьте параметры Deployment'),
 read_failed:t('Cannot read the local Deployment','Не удалось прочитать локальный Deployment'),
 state_changed:t('State snapshot changed','Изменился снимок состояния'),
 plan_changed:t('Plan or target changed','Изменился план или цель'),
 source_changed:t('Artifact, commit or trusted source changed','Изменился артефакт, коммит или источник доверия'),
 scope_mismatch:t('Issuer or build identity mismatch','Издатель или данные сборки не совпадают'),
 replay:t('Run already used','Запуск уже использован'),
 expired:t('Signature expired','Срок подписи истёк'),
 invalid_signature:t('Invalid signature','Неверная подпись'),
 invalid_key:t('Invalid trust key','Недействительный доверенный ключ'),
 invalid_store:t('Replay store unavailable','Хранилище проверок недоступно'),
 invalid_policy:t('Invalid local policy','Недействительная локальная политика')
 }
 const proof=row.proof,b=proof?.build
 const warning=row.proof?t('Dry run. Local proxy checked at review, no backend lock.','Только анализ. Прокси проверен при сверке, блокировки состояния нет.'):t('Dry run only. Unverified export.','Только анализ. Неподтверждённый экспорт.')
 info.textContent=warning+' '+(row.refusal?(reasons[row.refusal]||t('Verification refused','Проверка отклонена')):row.state==='expired'?t('Approval expired','Срок согласования истёк'):row.state==='cancelled'?t('Cancelled or revoked','Отменено или доступ отозван'):b?t('Broker checked signature and artifact','Брокер проверил подпись и артефакт'):t('No signed artifact','Нет подписанного артефакта'))
 if(!row.refusal&&proof?.workload)info.textContent+=' · '+t('Deployment checked via local proxy','Deployment проверен через локальный прокси')+' '+[proof.workload.namespace,proof.workload.name,proof.workload.container].join('/')+' · '+proof.workload.repository
 if(b)info.textContent+=' · '+[b.issuer,b.provider,b.project,b.workflow,'#'+b.run,b.sha,b.digest,proof.target,'state '+proof.state,'plan '+proof.plan,'key '+b.key].join(' · ')
 line.append(info)
 }
 if(row.input){
 const detail=document.createElement('code')
 detail.textContent=row.actor+' / '+row.input+' / '+row.deadline
 line.append(detail)
 }
 if(row.lab){
 const l=row.lab,info=document.createElement('code')
 const local=['terraform','tofu','ansible'].includes(l.adapter)
 info.className='labdiff'
 info.textContent=[t('Disposable lab only','Только одноразовый стенд'),l.operation==='repair'?t('Repair','Исправление'):t('Revert to failed probe','Вернуть неисправную пробу'),l.target,l.path,l.before+' → '+l.after,(local?(l.adapter==='ansible'?t('Lab ID','ID стенда'):'Lineage'):'namespace UID')+' '+l.namespace_uid,'UID '+l.uid,(local?t('Serial','Номер состояния'):'RV')+' '+l.resource_version,t('Snapshot','Снимок')+' '+l.snapshot,t('Incident','Инцидент')+' '+l.incident].join(' / ')
 if(l.adapter)info.textContent+=' / '+[l.adapter,t('Revision','Ревизия')+' '+l.revision,t('Source','Исходник')+' '+l.source,(local?t('Plan / diff','План / изменения'):t('Render','Рендер'))+' '+l.render].join(' / ')
 if(l.adapter==='ssh')info.textContent=[t('SSH inspection only','Только проверка SSH'),l.target,l.path,l.snapshot,l.source,l.render].join(' / ')
 if(row.lab_after)info.textContent+=' / '+t('Read-back SHA-256','SHA-256 результата')+' '+row.lab_after
 if(row.state==='uncertain')info.textContent+=' / '+t('Check actual state before any new request','Перед новой заявкой сверьте фактическое состояние')
 if(row.state==='leased')info.textContent+=' / '+t('Authorization consumed. Awaiting read-back.','Разрешение использовано. Ожидается проверка результата.')
 if(row.credential_ref)info.textContent+=' / '+t('Runner credential ID','ID ключа исполнителя')+' '+row.credential_ref
 line.append(info)
 if(row.state==='pending'&&records.role==='approver'){
 const consent=document.createElement('button')
 consent.className='labapprove'
 consent.textContent=t('Approve this test change once','Согласовать тестовое изменение один раз')
 consent.onclick=()=>perform(async()=>{await post('approve',[row.id,row.action,row.input,row.actor]);await refresh()})
 line.append(consent)
 }
 }
 if(!row.lab&&row.state==='pending'&&records.role==='approver'){
 approvalControls(line,row)
 }
 if(['operator','approver'].includes(records.role)&&['pending','queued','leased'].includes(row.state)&&!(row.lab&&row.state==='leased')){
 const cancel=document.createElement('button')
 cancel.textContent=t('Cancel','Отменить')
 cancel.onclick=()=>perform(async()=>{await post('cancel',[row.id]);await refresh()})
 line.append(cancel)
 }
 if(['pending','queued','leased'].includes(row.state)){
 const resume=document.createElement('button')
 resume.textContent=t('Watch status','Следить за состоянием')
 resume.onclick=()=>perform(()=>watch(row.id))
 line.append(resume)
 }
 $('tasks').append(line)
 }
 $('events').replaceChildren()
 for(const e of [...(records.audit||[])].reverse()){
 const line=document.createElement('div')
 line.textContent=e.at.slice(0,19)+' UTC · '+(e.principal||e.role)+' · '+e.id.slice(0,8)+' · '+e.state
 $('events').append(line)
 }
}
async function post(op,args,signal){
 const v=version
 const nonce=boot+'.'+Math.floor(Date.now()/1000)+'.'+crypto.randomUUID().replaceAll('-','')
 let res
 try{res=await fetch('/v1/'+project+'/'+op,{method:'POST',headers:{...(federation?{}:{Authorization:'Bearer '+key}),'Content-Type':'application/json','X-Request-ID':nonce},body:JSON.stringify(args),signal:signal?AbortSignal.any([signal,AbortSignal.timeout(25000)]):AbortSignal.timeout(25000),redirect:'error',credentials:federation?'same-origin':'omit',cache:'no-store',keepalive:op==='logout'})
 }catch(e){if(v===version&&!signal?.aborted&&op!=='logout')expire();throw e}
 if(v===version&&(res.status===401||res.status===403)&&op!=='logout')expire()
 if(v!==version||!res.ok)throw Object.assign(Error(),{status:res.status})
 if(op==='stream')return res
 const data=await res.json()
 if(v!==version)throw Error()
 return data
}
async function refresh(){
 const v=version
 const next=await post('history',[])
 if(v!==version)return
 if(next.workspace?.project!==project&&next.role!=='admin'){expire();throw Error()}
 records=next
 if(passwordMode&&records.role==='admin')await manage()
 if(v!==version)return
 $('scope').textContent=project+' / '+records.role
 $('identity').hidden=true;$('sso').hidden=true;$('login').hidden=true
 $('session').hidden=false
 render()
}
function clearOptions(){
 $('memoryActions').hidden=true
 $('exportMemory').onclick=$('eraseMemory').onclick=null
 $('mode').replaceChildren()
 $('share').checked=$('remember').checked=false
 $('assist').hidden=true
}
function reset(){
 clearOptions()
 roster=null;$('inviteMail').value='';$('ack').textContent='';$('boundary').textContent='';$('labFile').value=''
 card=null;pendingOnly=false;navigate('')
 $('action').selectedIndex=0
 clearInterval(heartbeat);clearTimeout(expiry);deadline=null
 reading?.abort();reading=null
 $('command').value='investigate';$('output').textContent=''
 traceRequest?.abort();traceRequest=null
 trace=null
 $('past').hidden=true
 $('past').textContent=''
 observation=null
 $('sha').value='';version++;controller?.abort();key='';project='';records={};$('token').value='';$('scope').textContent='';$('status').textContent='';$('identity').hidden=!passwordMode;$('pw').value='';$('sso').hidden=passwordMode||!federation;$('login').hidden=!!federation;$('session').hidden=true;render()
}
async function perform(fn){
 const v=version
 $('status').textContent=''
 try{await fn()}catch(e){if(v===version&&e.name!=='AbortError')$('status').textContent=({
 409:t('State changed. Review the current task before retrying.','Состояние изменилось. Сверьте задачу перед повтором.'),
 429:t('Too many requests. Wait before retrying.','Слишком много запросов. Повторите позже.'),
 503:t('Source or journal unavailable. No result confirmed.','Источник или журнал недоступен. Результат не подтверждён.')
 })[e.status]||t('Check access and refresh history before retrying.','Проверьте доступ и обновите историю перед повтором.')}
}
async function watch(id){
 const v=version
 controller?.abort()
 const ctrl=controller=new AbortController()
 while(v===version&&!ctrl.signal.aborted){
 if(federation){
 await refresh()
 if(!records.tasks?.some(t=>t.id===id&&['pending','queued','leased'].includes(t.state)))return
 await new Promise(resolve=>setTimeout(resolve,3000))
 continue
 }
 const r=await post('stream',[id],ctrl.signal)
 const reader=r.body.pipeThrough(new TextDecoderStream()).getReader()
 let text=''
 while(true){
 const {value,done}=await reader.read()
 if(done)break
 if(ctrl.signal.aborted)return
 text+=value
 const lines=text.split('\n')
 text=lines.pop()
 for(const line of lines){
 const task=JSON.parse(line)
 if(v!==version||ctrl.signal.aborted)return
 await refresh()
 if(!['pending','queued','leased'].includes(task.state))return
 }
 }
 }
}
$('connect').onclick=()=>perform(async()=>{
 if($('connect').disabled)return
 $('connect').disabled=true
 const v=version
 try{
 project=$('project').value;key=$('token').value;$('token').value=''
 if(!/^[a-z][a-z0-9-]{0,31}$/.test(project)||!/^[a-f0-9]{64}$/.test(key))throw Error()
 boot=await (await fetch('/epoch',{signal:AbortSignal.timeout(10000),redirect:'error',credentials:'omit'})).text()
 if(v!==version)throw Error()
 const session=await post('session',[])
 if(v!==version)throw Error()
 key=session.token;deadline=Date.parse(session.expires)
 expiry=setTimeout(expire,Math.max(0,Math.min(900000,deadline-Date.now())))
 await refresh()
 if(v===version)heartbeat=setInterval(()=>{if(v===version)post('history',[]).catch(()=>{if(v===version)expire()})},60000)
 }catch(e){if(v===version)expire();throw e}finally{$('connect').disabled=false}
})
$('submit').onclick=()=>perform(async()=>{
 if($('submit').disabled)return
 $('submit').disabled=true
 try{const task=await post('submit',records.review?[$('action').value,$('sha').value.trim().toLowerCase()]:[$('action').value]);await refresh();perform(()=>watch(task.id))}finally{$('submit').disabled=false}
})
function disconnect(){
 if((key||federation)&&deadline)post('logout',[]).catch(()=>{})
 reset()
}
$('sso').onclick=()=>location.assign('/oidc/start')
$('endAll').onclick=()=>perform(async()=>{
 if(confirm(t('Revoke all web sessions including yours?','Отозвать все веб-сеансы, включая ваш?'))){await post('end-all',[]);reset()}
})
$('disconnect').onclick=disconnect
$('reload').onclick=()=>perform(refresh)
$('lang').onclick=()=>{ru=!ru;labels()}
addEventListener('pagehide',disconnect)
addEventListener('pageshow',()=>{if(deadline&&Date.now()>=deadline)expire()})
labels()
;(async()=>{
 const mode=await (await fetch('/access-mode',{credentials:'omit',redirect:'error'})).json()
 if(!mode.project)return
 federation=mode.project
 passwordMode=!!mode.password
 inviteOnly=!mode.registration;labels()
 $('register').hidden=!!confirmation
 $('recover').hidden=!!confirmation
 $('mail').parentElement.hidden=!!confirmation
 if(confirmation)$('pw').autocomplete='new-password'
 reset()
 if(confirmation&&passwordMode)return
 project=federation
 const v=version
 boot=await (await fetch('/epoch',{credentials:'omit',redirect:'error'})).text()
 if(v!==version)return
 await refresh()
 if(v!==version)return
 deadline=Date.now()+900000
 expiry=setTimeout(expire,900000)
 heartbeat=setInterval(()=>{if(v===version)post('history',[]).catch(()=>{if(v===version)expire()})},60000)
})().catch(()=>{if(federation)reset()})
})()