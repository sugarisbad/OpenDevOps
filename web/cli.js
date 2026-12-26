'use strict'
;(function(){
const $=id=>document.getElementById(id), en=document.documentElement.lang==='en', t=(ru,enText)=>en?enText:ru
const files=Object.create(null), names=Object.create(null)
let worker, startup, pending, history=[], cursor=0, seq=0, total=0, epoch=0, last='', timer
const max=10*1024**2, maxTotal=20*1024**2
const input=$('command'), transcript=$('transcript')
function append(text,kind='out'){
 const el=document.createElement('pre');el.className=kind;el.textContent=text;transcript.append(el)
 while(transcript.children.length>200)transcript.firstElementChild.remove()
 transcript.scrollTop=transcript.scrollHeight
}
function note(text){append(text,'note')}
function status(text){$('engine').textContent=text}
function listing(){const list=Object.keys(files).map(k=>k+' — '+names[k]);$('filelist').textContent=list.length?list.join(' | '):t('Нет прикреплённых файлов.','No files attached.')}
function dispose(cancel=true){if(cancel)epoch++;clearTimeout(timer);worker?.terminate();worker=undefined;startup=undefined;if(pending){pending.reject(Error(t('Запрос отменён.','Request cancelled.')));pending=undefined}}
function load(){
 if(startup)return startup
 status(t('Загрузка WASM…','Loading WASM…'))
 startup=new Promise((resolve,reject)=>{
  const w=new Worker('/worker.js');worker=w
  const fail=()=>{if(worker!==w)return;reject(Error(t('Ошибка WASM. Нажмите повторно или сбросьте.','WASM failed; retry or reset.')));if(pending){pending.reject(Error('WASM failed'));pending=undefined}dispose(false)}
  w.onerror=fail
  w.onmessage=({data})=>{
   if(worker!==w)return
   if(data.failed===true)return fail()
   if(data.ready){clearTimeout(timer);status('WASM · offline');resolve();return}
   if(pending){clearTimeout(timer);const p=pending;pending=undefined;p.resolve(data)}
  }
  timer=setTimeout(fail,60000)
 })
 return startup
}
async function run(command){
 if(!command.trim())return
 if(pending||input.disabled)return note(t('Дождитесь выполнения.','Wait for the current command.'))
 const generation=epoch
 // Do not store arbitrary strings from the command line in history if they
 // resemble secrets. History is session only and never sent to any server.
 if(/(token|password|passphrase|secret|api[-_]?key|authorization)/i.test(command)){input.value='';return note(t('Не вводите секреты в терминал.','Do not enter secrets in the terminal.'))}
 {
   history.push(command);history=history.slice(-100)
 }
 cursor=history.length;input.value='';append('$ '+command,'cmd')
 if(command==='clear'){transcript.replaceChildren();return}
 if(command==='files'){note($('filelist').textContent);return}
 input.disabled=true
 try{
  await load()
  if(generation!==epoch)return
  const result=await new Promise((resolve,reject)=>{
    pending={resolve,reject};timer=setTimeout(()=>{if(pending){pending.reject(Error(t('Время выполнения истекло.','Execution timed out.')));pending=undefined;dispose(false)}},30000)
    worker.postMessage({kind:'cli',command,files})
  })
  if(generation!==epoch)return
  last=result.error?result.error:result.output||JSON.stringify(result,null,2);append(last,result.error?'err':'out')
 }catch(e){if(generation===epoch){append(e.message||String(e),'err');status(t('Ошибка / повторите','Error / retry'))}}
 finally{input.disabled=false;input.focus()}
}
$('commandForm').addEventListener('submit',e=>{e.preventDefault();run(input.value.trim())})
input.addEventListener('keydown',e=>{if(e.key==='ArrowUp'||e.key==='ArrowDown'){e.preventDefault();cursor=Math.max(0,Math.min(history.length,cursor+(e.key==='ArrowUp'?-1:1)));input.value=history[cursor]||''}})
for(const b of document.querySelectorAll('[data-command]'))b.onclick=()=>run(b.dataset.command)
$('attach').addEventListener('change',async e=>{
 const generation=epoch
 for(const file of e.target.files){
  if(generation!==epoch)break
  if(file.size>max||total+file.size>maxTotal||Object.keys(files).length>=20){append(t('Лимит файлов: 10 МБ на файл, 20 МБ суммарно, 20 файлов.','File limit: 10 MB per file, 20 MB total, 20 files.'),'err');continue}
  try{const content=await file.text();if(generation!==epoch)break;const alias='f'+(++seq);files[alias]=content;names[alias]=file.name;total+=file.size;note(alias+' — '+file.name)}catch{append(t('Не удалось прочитать файл.','Could not read file.'),'err')}
 }
 e.target.value='';listing()
})
$('clear').onclick=()=>transcript.replaceChildren()
$('reset').onclick=()=>{dispose();for(const k of Object.keys(files)){delete files[k];delete names[k]}seq=total=0;history=[];cursor=0;last='';transcript.replaceChildren();listing();status('WASM');input.disabled=false;welcome()}
$('copy').onclick=async()=>{if(!last)return note(t('Нет результата.','No result.'));try{await navigator.clipboard.writeText(last);note(t('Скопировано.','Copied.'))}catch{note(t('Выделите результат и скопируйте вручную.','Select the output and copy manually.'))}}
$('export').onclick=()=>{if(!last)return note(t('Нет результата.','No result.'));const url=URL.createObjectURL(new Blob([last],{type:'text/plain;charset=utf-8'})),a=document.createElement('a');a.href=url;a.download='opendevops-result.txt';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000)}
function welcome(){note(t('Введите help. Анализ выполняется локально. Прикрепляйте только обезличенные данные.','Type help. Analysis runs locally. Attach only sanitized data.'))}
listing();welcome();window.addEventListener('pagehide',()=>dispose())
})()
