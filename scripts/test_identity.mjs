// Isolated loopback fixture launched by TestIdentityPG. Never print tokens.
import {spawn} from "node:child_process"
import {readFile,mkdtemp,rm} from "node:fs/promises"
import {tmpdir} from "node:os"
import {join} from "node:path"
import {createHash,randomBytes} from "node:crypto"
import {createInterface} from "node:readline"
const [origin,spki]=process.argv.slice(2)
if(!/^https:\/\/127\.0\.0\.1:\d+$/.test(origin))throw Error("loopback only")
const input=createInterface({input:process.stdin})[Symbol.asyncIterator]()
const sleep=ms=>new Promise(r=>setTimeout(r,ms))
const profiles=[]
let stage="start"
let manager
async function browser(lang,email){
 if(manager){
 stage="invite"
 await manager.run("document.getElementById('ack').textContent='';document.getElementById('inviteMail').value='"+email+"'")
 await manager.click("invite")
 await manager.wait("document.getElementById('ack').textContent.length>0")
 }
 const profile=await mkdtemp(join(tmpdir(),"od-identity-"))
 const proc=spawn("google-chrome",["--headless=new","--disable-background-networking","--no-first-run","--user-data-dir="+profile,"--ignore-certificate-errors-spki-list="+spki,"--remote-debugging-port=0","about:blank"],{stdio:"ignore"})
 profiles.push({proc,profile})
 let port
 for(let i=0;i<300&&!port;i++){try{port=(await readFile(join(profile,"DevToolsActivePort"),"utf8")).split("\n")[0]}catch{await sleep(100)}}
 const target=(await(await fetch("http://127.0.0.1:"+port+"/json/list")).json()).find(x=>x.type==="page")
 const ws=new WebSocket(target.webSocketDebuggerUrl)
 await new Promise(resolve=>ws.onopen=resolve)
 let id=0
 function call(method,params={}){return new Promise((resolve,reject)=>{
 ws.onmessage=e=>{const x=JSON.parse(e.data);if(x.id===id)x.error?reject(Error()):resolve(x.result)}
 ws.send(JSON.stringify({id:++id,method,params}))})}
 const run=async expression=>(await call("Runtime.evaluate",{expression,returnByValue:true,awaitPromise:true})).result.value
 async function wait(q){for(let i=0;i<100;i++){try{if(await run(q))return}catch{}await sleep(100)}throw Error()}
 const click=id=>run("document.getElementById('"+id+"').click()")
 if(lang==="ru")await call("Emulation.setDeviceMetricsOverride",{width:375,height:812,deviceScaleFactor:1,mobile:true})
 await call("Page.navigate",{url:origin+"/"})
 async function ready(){
 await wait("document.getElementById('identity')?.hidden===false")
 if(await run("document.documentElement.lang")!==lang)await click("lang")
 await run("document.getElementById('mail').value='"+email+"'")
 }
 const password=()=>randomBytes(22).toString("hex")
 async function enroll(action){
 stage=lang+" "+action
 await ready()
 await click(action)
 console.log("mail")
 const link=(await input.next()).value
 if(!link.startsWith(origin+"/#confirm="))throw Error()
 await call("Page.navigate",{url:"about:blank"})
 await wait("location.href==='about:blank'")
 await call("Page.navigate",{url:link})
 await wait("document.getElementById('pw')?.autocomplete==='new-password'&&!location.hash")
 const pw=password()
 await run("document.getElementById('pw').value='"+pw+"'")
 await click("signin")
 stage=lang+" confirmation"
 await wait("document.getElementById('pw')?.autocomplete==='current-password'&&!document.getElementById('identity').hidden")
 await ready()
 if(action==="register"){
 if(!manager){
 console.log("bootstrap")
 if((await input.next()).value!=="ok")throw Error()
 }else{
 stage="membership"
 await manager.click("reload")
 const find="[...document.querySelectorAll('#roster article')].find(x=>x.textContent.includes('"+email+"'))"
 await manager.wait("!!"+find)
 const role=lang==="en"?"operator":"approver"
 await manager.run("window.confirm=()=>true;document.getElementById('ack').textContent='';var row="+find+";row.querySelector('select').value='"+role+"';row.querySelector('button').click()")
 await manager.wait("document.getElementById('ack').textContent.length>0")
 }
 }
 stage=lang+" login"
 await run("document.getElementById('pw').value='"+pw+"'")
 await click("signin")
 await wait("!document.getElementById('session').hidden")
 if(await run("document.cookie.includes('od-session')"))throw Error()
 }
 await enroll("register")
 return {wait,run,click,enroll}
}
try{
 manager=await browser("en","admin@example.invalid")
 await manager.wait("!document.getElementById('access').hidden")
 const op=await browser("en","operator@example.invalid")
 stage="model and scoped memory"
 await op.wait("!!document.querySelector('#mode option[value=pilot]')")
 await op.run("document.getElementById('mode').value='pilot';document.getElementById('remember').checked=true")
 await op.click("inspect")
 await op.wait("document.querySelector('#visual').textContent.includes('accepted')&&!document.body.textContent.includes('CANARY')&&!document.getElementById('unsafe-marker')")
 await op.click("incidents")
 await op.wait("!document.querySelector('#memoryActions').hidden&&document.querySelector('#past').textContent.includes('POD002')")
 await op.run("window.confirm=()=>true")
 await op.click("eraseMemory")
 await op.wait("document.querySelector('#memoryActions').hidden")
 stage="budget"
 await op.run("document.getElementById('mode').value='pilot'")
 await op.click("inspect")
 await op.wait("document.querySelector('#visual').textContent.includes('budget_exhausted')")
 stage="SRE snapshot"
 await op.click("sre")
 await op.wait("document.querySelector('#visual').textContent.includes('Current snapshot')")
 stage="submit"
 const body='["DEV001","DEV002"]'
 const hash=createHash("sha256").update(body).digest("hex")
 await op.run("document.getElementById('sha').value='"+hash+"';document.getElementById('action').value='triage'")
 await op.click("submit")
 await op.wait("document.getElementById('tasks').textContent.includes('pending')")
 const rev=await browser("ru","review@example.invalid")
 stage="review"
 await rev.wait("document.querySelector('.verify')&&document.getElementById('submit').hidden")
 await rev.run(`(()=>{const f=document.querySelector('#tasks input[type=file]'),d=new DataTransfer();d.items.add(new File(['${body}'],'codes.json'));f.files=d.files;f.dispatchEvent(new Event('change'));const v=document.querySelector('.verify');v.value='${hash}';v.dispatchEvent(new Event('input'))})()`)
 await rev.wait("document.querySelector('.approve')?.disabled===false")
 await rev.run("document.querySelector('.approve').click()")
 await rev.wait("document.getElementById('tasks').textContent.includes('queued')")
 for(;;){
 stage="request adapter"
 console.log("next")
 const payload=(await input.next()).value
 if(payload==="done")break
 const tuple=JSON.parse(payload),action=tuple[0],adapter=tuple[6]||"kubernetes"
 if(!["kubernetes","helm","compose","terraform","tofu","ansible","ssh"].includes(adapter))throw Error()
 async function checkHTTP(code){
 stage="live kind SRE "+code
 await op.click("sre")
 await op.wait("document.querySelector('#visual').textContent.includes('HTTP "+code+"')")
 }
 if(adapter==="kubernetes"&&action==="repair")await checkHTTP(502)
 stage="prepare "+action+" "+adapter
 await op.run("document.getElementById('adapter').value='"+adapter+"'")
 await op.run(`(()=>{window.confirm=()=>true;const d=new DataTransfer();d.items.add(new File([${JSON.stringify(payload)}],'plan.json'));document.getElementById('labFile').files=d.files})()`)
 if(action==="repair"&&adapter==="ansible"){
 await op.run("document.getElementById('adapter').value='ssh'")
 await op.click("propose")
 await op.wait("document.getElementById('status').textContent.includes('1 KiB')")
 await op.run("document.getElementById('adapter').value='ansible'")
 }
 await op.click("propose")
 stage="propose "+action+" "+adapter
 await op.wait("document.querySelector('#tasks article')?.textContent.includes('pending')&&document.querySelector('.labdiff')?.textContent.includes('lab-runner')")
 await rev.click("reload")
 await rev.wait("!!document.querySelector('.labapprove')")
 stage="approve "+action+" "+adapter
 await rev.run("document.querySelector('.labapprove').click()")
 await rev.wait("document.querySelector('#tasks article').textContent.includes('queued')")
 console.log("run")
 if((await input.next()).value!=="ok")throw Error()
 await op.click("reload")
 await op.wait("document.querySelector('#tasks article').textContent.includes('"+(action==="inspect"?"inspected":action==="repair"?"verified":"reverted")+"') && /Read-back SHA-256 [0-9a-f]{64}/.test(document.querySelector('#tasks .labdiff').textContent)")
 if(adapter==="kubernetes")await checkHTTP(action==="repair"?200:502)
 }
 await rev.click("disconnect")
 await op.click("disconnect")
 await sleep(500)
 await op.enroll("recover")
 stage="scope freeze"
 await manager.click("suspend")
 await manager.wait("document.getElementById('suspend').textContent==='Resume access'")
 await op.click("reload")
 await op.wait("document.getElementById('session').hidden")
 await manager.click("suspend")
 await manager.wait("document.getElementById('suspend').textContent==='Pause access'")
 stage="isolated peer switch"
 await manager.run("document.querySelector('#peers button').click()")
 await manager.wait("location.hostname==='127.0.0.2'&&document.getElementById('identity')?.hidden===false")
 if(await manager.run("!document.getElementById('session').hidden||document.getElementById('mail').value!==''"))throw Error()
 console.log("pass")
}catch{console.log("fail "+stage);process.exitCode=1}
finally{for(const {proc,profile} of profiles){proc.kill();await sleep(400);await rm(profile,{recursive:true,force:true,maxRetries:3})}process.exit(process.exitCode||0)}
