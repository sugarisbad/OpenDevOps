'use strict'
const el=x=>document.querySelector(x),email=el('input'),pass=el('[type=password]'),snap=el('textarea')
let token=location.hash.slice(1),en=navigator.language.startsWith('en'),active=false,busy=false
history.replaceState(null,'','/console/')
const t=(ru,eng)=>en?eng:ru
function draw(){
 document.documentElement.lang=en?'en':'ru'
 el('#lang').textContent=en?'RU':'EN'
 el('h1').textContent=active?t('Мои расследования','My investigations'):token?t('Новый пароль','New password'):t('Вход и регистрация','Sign in or register')
 el('p').textContent=active?t('Только диагностика. Уберите секреты до отправки. Сохраняются последние 20 отчётов.','Diagnostics only. Remove secrets first. Last 20 reports retained.'):token?t('Задайте пароль и войдите заново.','Set a password and sign in again.'):t('Для регистрации или сброса укажите только email. Ссылка действует 20 минут.','Enter only your email to register or reset. Links expire in 20 minutes.')
 el('#account').hidden=active;email.parentElement.hidden=!!token;el('#panel').hidden=!active
 el('span').textContent=t('Пароль от 12 символов','Password, 12+ characters')
 pass.autocomplete=token?'new-password':'current-password'
 snap.placeholder=t('Обезличенный журнал','Sanitized logs');snap.setAttribute('aria-label',snap.placeholder)
 const labels=active?{diagnose:t('Проверить','Diagnose'),history:t('История','History'),clear:t('Удалить историю','Clear history'),logout:t('Выйти','Sign out')}:token?{confirm:t('Сохранить','Save')}:{login:t('Войти','Sign in'),register:t('Регистрация','Register'),reset:t('Сбросить пароль','Reset password')}
 const nav=el('nav');nav.replaceChildren()
 for(const [op,title] of Object.entries(labels)){const b=document.createElement('button');b.textContent=title;b.onclick=()=>run(op);nav.append(b,' ')}
}
async function run(op){
 if(busy||op==='clear'&&!confirm(t('Удалить все отчёты?','Delete all reports?')))return
 busy=true;const out=el('output');out.textContent='…'
 const body={op}
 if(['login','register','reset'].includes(op))body.email=email.value
 if(['login','confirm'].includes(op))body.password=pass.value
 if(op==='confirm')body.token=token
 if(op==='diagnose')body.snapshot=snap.value
 pass.value=''
 try{
 const r=await fetch('/console/api',{method:'POST',headers:{'Content-Type':'application/json','X-Console':'1'},body:JSON.stringify(body),redirect:'error'})
 if(!r.ok){if(r.status===401){active=false;el('pre').textContent='';snap.value='';draw()}throw Error(String(r.status))}
 const result=await r.json()
 if(op==='login')active=true
 if(op==='logout'){active=false;snap.value='';email.value='';el('pre').textContent=''}
 if(op==='confirm')token=''
 if(Array.isArray(result))el('pre').textContent=result.length?JSON.stringify(result,null,2):t('История пуста','No reports')
 draw()
 out.textContent=['register','reset'].includes(op)?t('Если запрос допустим, проверьте почту.','If eligible, check your inbox.'):t('Готово','Done')
 }catch(e){out.textContent=e.message==='429'?t('Повторите позже','Try again later'):t('Проверьте данные, срок ссылки или доступность сервера.','Check credentials, link expiry or service availability.')}
 finally{busy=false}
}
el('#lang').onclick=drawLanguage
function drawLanguage(){en=!en;draw()}
draw()
