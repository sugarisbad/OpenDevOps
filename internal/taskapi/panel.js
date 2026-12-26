(()=>{
"use strict"
const $=id=>document.getElementById(id)
let ru=navigator.language.startsWith('ru'),key='',project='',boot='',controller,version=0,records={}
const t=(en,local)=>ru?local:en
function labels(){
 document.documentElement.lang=ru?'ru':'en'
 for(const [id,en,local] of [
 ['ai','Local AI · priority','Локальный ИИ · приоритет'],['lang','RU','EN'],['title','Connected checks','Подключённые проверки'],['hint','Same-origin task API. Only counts or one rule ID leave the runner. Never enter cloud credentials.','API на этом сервере. Исполнитель отправляет только счётчики или код правила. Не вводите облачные ключи.'],
 ['pl','Project','Проект'],['tl','Task access token','Токен доступа к задачам'],['connect','Connect','Подключиться'],['disconnect','Disconnect','Отключиться'],['submit','Queue review','Поставить в очередь'],['reload','Refresh','Обновить'],['history','Task history','История задач'],['audit','Activity','Журнал']])$(id).textContent=t(en,local)
 render()
}
function render(){
 const canSubmit=['operator','advisor','automation-iac'].includes(records.role)
 $('submit').hidden=$('action').hidden=!canSubmit
 $('scoped').disabled=!records.review||records.role!=='operator'
 $('fingerprint').hidden=!canSubmit||!records.review
 $('tasks').replaceChildren()
 for(const row of [...(records.tasks||[])].reverse()){
 const line=document.createElement('article')
 line.textContent=row.id.slice(0,8)+' · '+row.action+' · '+row.state+' · '+(row.priority||t('findings','сигналы')+' '+row.findings)
 if(row.input){
 const detail=document.createElement('code')
 detail.textContent=row.actor+' / '+row.input+' / '+row.deadline
 line.append(detail)
 }
 if(row.state==='pending'&&records.role==='approver'){
 const approve=document.createElement('button')
 const verify=document.createElement('input')
 verify.placeholder=t('Independent fingerprint','\u041f\u0440\u043e\u0432\u0435\u0440\u043e\u0447\u043d\u044b\u0439 SHA-256')
 verify.autocomplete='off'
 verify.spellcheck=false
 verify.maxLength=64
 verify.oninput=()=>{approve.disabled=verify.value.trim().toLowerCase()!==row.input}
 line.append(verify)
 approve.disabled=true
 approve.className='approve'
 approve.textContent=t('Approve for 60 seconds','Согласовать на 60 секунд')
 approve.onclick=()=>perform(async()=>{await post('approve',[row.id,row.action,row.input,row.actor]);await refresh();perform(()=>watch(row.id))})
 line.append(approve)
 }
 if(['operator','approver'].includes(records.role)&&['pending','queued','leased'].includes(row.state)){
 const cancel=document.createElement('button')
 cancel.textContent=t('Cancel','Отменить')
 cancel.onclick=()=>perform(async()=>{await post('cancel',[row.id]);await refresh()})
 line.append(cancel)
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
 const res=await fetch('/v1/'+project+'/'+op,{method:'POST',headers:{Authorization:'Bearer '+key,'Content-Type':'application/json','X-Request-ID':nonce},body:JSON.stringify(args),signal,redirect:'error',credentials:'omit',cache:'no-store'})
 if(v!==version||!res.ok)throw Error()
 if(op==='stream')return res
 const data=await res.json()
 if(v!==version)throw Error()
 return data
}
async function refresh(){
 records=await post('history',[])
 $('scope').textContent=project+' / '+records.role
 $('login').hidden=true
 $('session').hidden=false
 render()
}
function reset(){
 $('sha').value='';version++;controller?.abort();key='';project='';records={};$('token').value='';$('scope').textContent='';$('status').textContent='';$('login').hidden=false;$('session').hidden=true;render()
}
async function perform(fn){
 const v=version
 $('status').textContent=''
 try{await fn()}catch(e){if(v===version&&e.name!=='AbortError')$('status').textContent=t('Check access and refresh history before retrying.','Проверьте доступ и обновите историю перед повтором.')}
}
async function watch(id){
 controller?.abort()
 const ctrl=controller=new AbortController()
 while(!ctrl.signal.aborted){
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
 boot=await (await fetch('/epoch',{redirect:'error',credentials:'omit'})).text()
 if(v!==version)throw Error()
 await refresh()
 }catch(e){key='';throw e}finally{$('connect').disabled=false}
})
$('submit').onclick=()=>perform(async()=>{
 if($('submit').disabled)return
 $('submit').disabled=true
 try{const task=await post('submit',records.review?[$('action').value,$('sha').value.trim().toLowerCase()]:[$('action').value]);await refresh();perform(()=>watch(task.id))}finally{$('submit').disabled=false}
})
$('disconnect').onclick=reset
$('reload').onclick=()=>perform(refresh)
$('lang').onclick=()=>{ru=!ru;labels()}
addEventListener('pagehide',reset)
labels()
})()