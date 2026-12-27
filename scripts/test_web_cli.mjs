// Run after scripts/build_web.py: node scripts/test_web_cli.mjs
// Requires Node 22+ and Chrome/Chromium. BROWSER may specify executable.
import {spawn,execFileSync} from "node:child_process";
import {createServer} from "node:http";
import {readFile,mkdtemp,rm,writeFile} from "node:fs/promises";
import {resolve,join,extname,sep} from "node:path";
import {tmpdir} from "node:os";
import {strict as assert} from "node:assert";
const root=resolve("dist/web"), profile=await mkdtemp(join(tmpdir(),"od-browser-test-"));
const browser=process.env.BROWSER || (process.platform==="win32"?"C:/Program Files/Google/Chrome/Application/chrome.exe":"chromium");
const mime={".html":"text/html",".js":"application/javascript",".wasm":"application/wasm",".json":"application/json",".css":"text/css",".svg":"image/svg+xml"};
const server=createServer(async(req,res)=>{
 try{
  let path=resolve(root,"."+new URL(req.url,"http://localhost").pathname);
  if(!path.startsWith(root+sep)&&path!==root)throw Error();
  if(req.url.endsWith("/"))path=join(path,"index.html");
  res.writeHead(200,{"Content-Type":mime[extname(path)]||"application/octet-stream"});
  res.end(await readFile(path));
 }catch{res.end()}
});
await new Promise(r=>server.listen(0,"127.0.0.1",r));
const origin="http://127.0.0.1:"+server.address().port;
const proc=spawn(browser,["--headless=new","--disable-gpu","--no-first-run","--user-data-dir="+profile,"--remote-debugging-port=0","about:blank"],{stdio:"ignore",windowsHide:true});
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
let socket, pending=new Map(), id=0;
try{
 let port;
 for(let i=0;i<100&&!port;i++){try{port=(await readFile(join(profile,"DevToolsActivePort"),"utf8")).split("\n")[0]}catch{await sleep(100)}}
 assert(port,"headless browser unavailable");
 const targets=await (await fetch("http://127.0.0.1:"+port+"/json/list")).json();
 socket=new WebSocket(targets.find(x=>x.type==="page").webSocketDebuggerUrl)
 await new Promise((resolve,reject)=>{socket.onopen=resolve;socket.onerror=reject})
 socket.onmessage=({data})=>{const x=JSON.parse(data),p=pending.get(x.id);if(p){pending.delete(x.id);x.error?p.reject(x.error):p.resolve(x.result)}}
 function cdp(method,params={}){return new Promise((resolve,reject)=>{const n=++id;pending.set(n,{resolve,reject});socket.send(JSON.stringify({id:n,method,params}))})}
 async function evaluate(expression){const r=await cdp("Runtime.evaluate",{expression,returnByValue:true,awaitPromise:true});if(r.exceptionDetails)throw Error(JSON.stringify(r.exceptionDetails));return r.result.value}
 async function until(expression){for(let i=0;i<240;i++){if(await evaluate(expression))return;await sleep(250)}throw Error("timeout: "+expression)}
 await cdp("Page.navigate",{url:origin+"/cli/"})
 await until("document.readyState==='complete' && !!document.querySelector('#commandForm')")
 assert.equal(await evaluate("document.documentElement.lang"),"ru")
 async function run(cmd,needle){const baseline=await evaluate("document.querySelectorAll('#transcript pre').length");await evaluate("document.querySelector('#command').value="+JSON.stringify(cmd)+";document.querySelector('#commandForm').requestSubmit();true");await until("document.querySelectorAll('#transcript pre').length>"+(baseline+1)+" && !document.querySelector('#command').disabled");const result=await evaluate("document.querySelector('#transcript pre:last-child').textContent");assert(result.includes(needle),cmd+": "+result)}
 await run("help","OpenDevOps browser CLI");
 await run("version","3.0.0");
 await run("demo ci","failed");
 await run("demo terraform","replace");
 await run("demo ansible","failed");
 await run("demo review","findings");
 await run("ssh example","unsupported browser command");
 await evaluate(`(()=>{const dt=new DataTransfer();dt.items.add(new File(['Warning CrashLoopBackOff: OOMKilled'],'sample.log'));const x=document.querySelector('#attach');x.files=dt.files;x.dispatchEvent(new Event('change'));return true})()`)
 await until("document.querySelector('#filelist').textContent.includes('f1')")
 await run("diagnose f1","findings");
 await run("agent investigate f1","provide_followup_log");
 await run("ci f1","jobs");
 await run("ci missing","file alias not attached");
 await evaluate(`document.querySelector('#command').dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowUp'}));true`);
 assert.equal(await evaluate("document.querySelector('#command').value"),"ci missing");
 await evaluate("document.querySelector('#reset').click();true");
 assert(!(await evaluate("document.querySelector('#filelist').textContent.includes('f1')")));
 await cdp("Page.navigate",{url:origin+"/en/cli/"})
 await until("document.documentElement?.lang==='en' && document.readyState==='complete' && !!document.querySelector('#commandForm')")
 await cdp("Emulation.setDeviceMetricsOverride",{width:375,height:812,deviceScaleFactor:1,mobile:true})
 assert(await evaluate("document.documentElement.scrollWidth <= 375"),"mobile horizontal overflow")
 await run("version","Browser WASM")
 await cdp("Page.navigate",{url:origin+"/"})
 await until("!!document.querySelector('#browser_cli')")
 assert.equal(await evaluate("document.querySelector('#browser_cli').pathname"),"/cli/")
 // The approved Open Loop mark is visible on each localized entry point.
 for(const scheme of ["dark","light"]){
   await cdp("Emulation.setEmulatedMedia",{features:[{name:"prefers-color-scheme",value:scheme}]})
   await cdp("Emulation.setDeviceMetricsOverride",{width:1366,height:900,deviceScaleFactor:1,mobile:false})
   await cdp("Page.navigate",{url:origin+"/en/cli/"})
   await until("document.readyState==='complete' && document.querySelector('.brand img')?.naturalWidth>0")
   assert((await evaluate("document.querySelector('.brand img').currentSrc")).includes("wordmark-"+scheme+".svg"))
   assert(await evaluate("document.querySelector('.brand img').naturalWidth>0"))
   assert(await evaluate("document.documentElement.scrollWidth <= 1366"))
   await run("demo ci","failed")
   if(process.env.BRAND_PREVIEW_DIR){
      const shot=await cdp("Page.captureScreenshot",{format:"png"})
      await writeFile(join(process.env.BRAND_PREVIEW_DIR,"opendevops-cli-"+scheme+".png"),Buffer.from(shot.data,"base64"))
   }
   await cdp("Emulation.setDeviceMetricsOverride",{width:375,height:812,deviceScaleFactor:1,mobile:true})
   await cdp("Page.navigate",{url:origin+"/"})
   await until("document.readyState==='complete' && document.querySelector('.brand img')?.naturalWidth>0")
   assert(await evaluate("document.documentElement.scrollWidth <= 375"),"branded mobile overflow")
   if(process.env.BRAND_PREVIEW_DIR){
      const shot=await cdp("Page.captureScreenshot",{format:"png"})
      await writeFile(join(process.env.BRAND_PREVIEW_DIR,"opendevops-tools-"+scheme+"-mobile.png"),Buffer.from(shot.data,"base64"))
   }
 }
 // The dashboard operates on local files after worker initialization.
 await cdp("Network.enable")
 for(const [prefix,width] of [["/",1366],["/en/",375]]){
  await cdp("Emulation.setDeviceMetricsOverride",{width,height:920,deviceScaleFactor:1,mobile:width===375})
  const visit=async path=>{
   const url=origin+prefix+path
   await cdp("Page.navigate",{url})
   await until("location.href==="+JSON.stringify(url)+" && document.readyState==='complete'")
  }
  const click=async selector=>evaluate("document.querySelector("+JSON.stringify(selector)+").click();true")
  const switchTo=async name=>{
   await click('#console a[href="#'+name+'"]')
   await until("document.querySelector('#console a[aria-current]')?.hash==='#"+name+"'")
   assert(await evaluate("document.documentElement.scrollWidth<=innerWidth"),"overflow "+name)
  }
  const attach=async (id,text)=>evaluate("(()=>{const dt=new DataTransfer();dt.items.add(new File(["+JSON.stringify(text)+"],'sample.log'));const input=document.getElementById("+JSON.stringify(id)+");input.files=dt.files;input.dispatchEvent(new Event('change',{bubbles:true}));return true})()")
  await visit("")
  await until("document.querySelector('#runLocal')?.disabled===false")
  if(process.env.CONSOLE_SHOTS){
   const shot=await cdp("Page.captureScreenshot",{format:"png"})
   await writeFile(join(process.env.CONSOLE_SHOTS,"console-"+width+".png"),Buffer.from(shot.data,"base64"))
  }
  await cdp("Network.emulateNetworkConditions",{offline:true,latency:0,downloadThroughput:0,uploadThroughput:0})
  await click("#runLocal")
  await until("!!document.querySelector('#notice').textContent")
  await attach("primary","Warning CrashLoopBackOff: OOMKilled")
  await click("#runLocal")
  await until("document.querySelector('#analysis').textContent.includes('provide_followup_log')")
  await attach("later","Warning CrashLoopBackOff: OOMKilled")
  await click("#runLocal")
  await until("document.querySelector('#analysis').textContent.includes('persistent')")
  await click("#clearLocal")
  assert(await evaluate("!document.querySelector('#primary').files.length && !document.querySelector('#analysis pre')"))
  await click("#sample")
  await until("!!document.querySelector('#analysis pre')")
  await cdp("Network.emulateNetworkConditions",{offline:false,latency:0,downloadThroughput:-1,uploadThroughput:-1})
  await click("#clearLocal")
  await until("document.querySelector('#runLocal')?.disabled===false")
  await switchTo("checks")
  for(const kind of ["diagnose","review","ansible","opentofu"]){
   await evaluate("document.querySelector('#kind').value='"+kind+"';document.querySelector('#kind').dispatchEvent(new Event('change'));true")
   await click("#sample")
   await until("!document.querySelector('#sample').disabled")
   assert(await evaluate("!!document.querySelector('#analysis pre')"),kind+" "+await evaluate("document.querySelector('#notice').textContent"))
  }
  await switchTo("incident")
  await click("#advance")
  await until("location.hash==='#approvals' && !!document.querySelector('#advance')")
  await click("#advance")
  await click("#advance")
  assert(await evaluate("document.querySelector('#view').textContent.includes('HTTP 200')"))
  for(const page of ["history","audit","release","integrations","setup"]) {
   await switchTo(page)
   if(page==="audit")assert(await evaluate("document.querySelector('#view').textContent.includes('reviewer')"))
   if(page==="integrations")assert(await evaluate("document.querySelector('#filter').value='Lab only';document.querySelector('#filter').dispatchEvent(new Event('change'));document.querySelector('#directory').children.length===1"))
  }
  for(const path of ["#builder","github-actions/","kubernetes-helm/","terraform/"]){
   await visit(path)
   await until("!document.querySelector('#utilities')?.hidden && document.querySelector('#submit')?.disabled===false")
   if(path==="#builder"){
    await click("#example")
    await click("#submit")
   }else await click("#overview button")
   await until("document.querySelector('#report')?.hidden===false")
  }
  console.log("PASS visual console",prefix,width,"offline investigation, four file checks, demo, catalog and legacy routes")
 }
 // Optional real loopback task broker and outbound runner. No external accounts.
 if(process.env.OPENDEVOPS_TASK_BINARY){
   const {randomBytes,createHash}=await import("node:crypto")
   const {once}=await import("node:events")
   const binary=resolve(process.env.OPENDEVOPS_TASK_BINARY)
   const secret=()=>randomBytes(32).toString("hex")
   const operator=secret(),runner=secret(),reviewer=secret(),second=secret()
   const hash=v=>createHash("sha256").update(v).digest("hex")
   let proxy
   const memoryEnv={...process.env,OPENDEVOPS_MEMORY_KEY:secret(),OPENDEVOPS_MEMORY_DIR:profile,OPENDEVOPS_MEMORY_TENANT:"demo",OPENDEVOPS_MEMORY_ENV:"lab",OPENDEVOPS_MEMORY_ACTOR:"alice",OPENDEVOPS_MEMORY_PROJECT:"demo"}
   for(let i=0;i<2;i++){
     const result=JSON.parse(execFileSync(binary,["agent","investigate","--remember"],{env:memoryEnv,input:"CrashLoopBackOff CANARY",windowsHide:true}))
     assert.equal(result.prior_matches_advisory,i)
   }
   const api=spawn(binary,["tasks","serve","--listen","127.0.0.1:0","--journal",join(profile,"task-audit"),"--init-journal","--build-root",profile],{env:memoryEnv,windowsHide:true,stdio:["pipe","pipe","inherit"]})
   try{
     api.stdin.end("demo operator "+hash(operator)+" alice\ndemo runner "+hash(runner)+" fixture\ndemo approver "+hash(reviewer)+" bob\nsecond operator "+hash(second)+" charlie\n")
     const [data]=await once(api.stdout,"data")
     const base=data.toString().trim()
     assert.match(base,/^http:\/\/127\.0\.0\.1:\d+$/)
     await cdp("Emulation.setDeviceMetricsOverride",{width:375,height:720,deviceScaleFactor:1,mobile:true})
     await cdp("Page.navigate",{url:base+"/"})
     await until("document.readyState==='complete' && !!document.querySelector('#connect')?.textContent")
     const click=id=>evaluate("document.getElementById("+JSON.stringify(id)+").click();true")
     const login=async(token=operator)=>{
       await evaluate("document.querySelector('#project').value='demo';document.querySelector('#token').value="+JSON.stringify(token)+";true")
       await click("connect")
       await until("!document.querySelector('#session').hidden")
       assert(await evaluate("!document.querySelector('#token').value && !localStorage.length && !sessionStorage.length && !location.search"))
     }
     // A second identity and project exercise the visual console independently.
     const {mkdir:makeDir}=await import("node:fs/promises")
     const secondDir=join(profile,"second")
     await makeDir(secondDir,{recursive:true})
     await writeFile(join(secondDir,"incident.log"),"CrashLoopBackOff PRIVATE_CANARY")
     await evaluate("document.querySelector('#project').value='second';document.querySelector('#token').value="+JSON.stringify(operator)+";true")
     await click("connect")
     await until("!document.querySelector('#connect').disabled && !!document.querySelector('#status').textContent")
     assert(await evaluate("document.querySelector('#session').hidden && !document.querySelector('#token').value"))
     await evaluate("document.querySelector('#project').value='second';document.querySelector('#token').value="+JSON.stringify(second)+";true")
     await click("connect")
     await until("document.querySelector('#scope').textContent==='second / operator'")
     await cdp("Emulation.setDeviceMetricsOverride",{width:1366,height:900,deviceScaleFactor:1,mobile:false})
     await click("inspect")
     await until("!!document.querySelector('#recheck') && document.querySelector('#output').textContent.includes('provide_followup_log')")
     assert(await evaluate("document.querySelector('#visual').textContent.includes('incident.log') && !document.body.textContent.includes('PRIVATE_CANARY')"))
     await writeFile(join(secondDir,"followup.log"),"CrashLoopBackOff PRIVATE_CANARY")
     await click("recheck")
     await until("document.querySelector('#output').textContent.includes('persistent') && document.querySelector('#visual').textContent.includes('followup.log')")
     for(const lang of ['ru','en']){
       if(await evaluate('document.documentElement.lang')!==lang)await click("lang")
       assert(await evaluate("document.querySelector('#visual').textContent.includes('POD001') && document.documentElement.scrollWidth<=innerWidth"))
       if(process.env.CONSOLE_SHOTS){
         const shot=await cdp("Page.captureScreenshot",{format:"png"})
         await writeFile(join(process.env.CONSOLE_SHOTS,"broker-"+lang+".png"),Buffer.from(shot.data,"base64"))
       }
       await cdp("Emulation.setDeviceMetricsOverride",{width:375,height:812,deviceScaleFactor:1,mobile:true})
     }
     await click("sre")
     await until("document.querySelector('#visual').textContent.includes('unavailable')")
     await click("disconnect")
     assert(await evaluate("!document.querySelector('#visual').textContent && !document.querySelector('#output').textContent && !document.querySelector('#scope').textContent"))
     console.log("PASS connected workspace: isolated sign-in, followup, recheck, RU/EN, unavailable SRE, clear")
     await login()
     for(const lang of ["ru","en"]){
       if(await evaluate("document.documentElement.lang")!==lang)await click("lang")
       assert.equal(await evaluate("document.documentElement.lang"),lang)
       await click("incidents")
       await until("!document.querySelector('#past').hidden && document.querySelector('#past').textContent.includes('POD001')")
       assert(await evaluate("!document.querySelector('#past').textContent.includes('CANARY')"))
       assert(await evaluate("document.documentElement.scrollWidth<=innerWidth"))
     }
     const child=JSON.stringify({schemaVersion:2,mediaType:"application/vnd.oci.image.manifest.v1+json",config:{mediaType:"application/vnd.oci.image.config.v1+json",digest:"sha256:"+hash("{}"),size:2},layers:[]})
     const artifact=JSON.stringify({schemaVersion:2,mediaType:"application/vnd.oci.image.index.v1+json",manifests:[{mediaType:"application/vnd.oci.image.manifest.v1+json",digest:"sha256:"+hash(child),size:child.length,platform:{os:"linux",architecture:"amd64"}}]})
     const deploy=digest=>({apiVersion:"apps/v1",kind:"Deployment",metadata:{namespace:"demo",name:"api"},spec:{replicas:1,selector:{matchLabels:{app:"api"}},template:{spec:{containers:[{name:"app",image:"registry.test/demo@sha256:"+digest}]}}}})
     const old=deploy(hash("old"))
     const snapshot=JSON.stringify({...old,metadata:{...old.metadata,uid:"demo-id",resourceVersion:"10"}})
     let mode=""
     function observe(path,res){
       const metadata={namespace:"demo"}
       const annotations={"deployment.kubernetes.io/revision":mode==="stale"?"1":"2"}
       const owner=(kind,uid)=>[{kind,uid,controller:true}]
       const list=(kind,entry)=>({kind:kind+"List",metadata:{resourceVersion:"22"},items:[entry]})
       const yes=type=>({type,status:"True"})
       let doc
       if(path.includes("/deployments/")){
         const d=deploy(hash(artifact))
         doc={...d,metadata:{...d.metadata,uid:"demo-id",generation:2,resourceVersion:"11",annotations},status:{observedGeneration:2,replicas:1,updatedReplicas:1,readyReplicas:1,availableReplicas:1,conditions:[yes("Available"),yes("Progressing")]}}
       }else if(path.includes("/replicasets?")){
         doc=list("ReplicaSet",{metadata:{...metadata,uid:"rs",annotations,ownerReferences:owner("Deployment","demo-id")}})
       }else if(path.includes("/pods?")){
         doc=list("Pod",{spec:{nodeName:"node-a"},metadata:{...metadata,uid:"pod",ownerReferences:owner("ReplicaSet","rs")},status:{phase:"Running",conditions:[yes("Ready")],containerStatuses:[{name:"app",ready:true,imageID:"registry.test/demo@sha256:"+hash(mode==="drift"?"bad":child),restartCount:mode==="restart"?8:0}]}})
       }else if(path==="/api/v1/nodes/node-a"){
         doc={kind:"Node",metadata:{uid:"node",name:"node-a",labels:{"kubernetes.io/os":"linux","kubernetes.io/arch":mode==="arch"?"arm64":"amd64"}},status:{nodeInfo:{operatingSystem:"linux",architecture:"amd64"}}}
       }else if(path.includes("/endpointslices?")){
         doc=list("EndpointSlice",{metadata:{...metadata,uid:"slice",labels:{"kubernetes.io/service-name":"api"},ownerReferences:owner("Service","svc")},endpoints:mode==="empty"?[]:[{addresses:["127.0.0.1"],conditions:{ready:true},targetRef:{kind:"Pod",namespace:"demo",uid:"pod"}}]})
       }else if(path.endsWith("/services/api")){
         doc={metadata:{...metadata,name:"api",uid:"svc"},spec:{selector:{app:"api"},ports:[{port:80,protocol:"TCP"}]}}
       }else if(path.endsWith("/proxy/healthz")){
         res.statusCode=mode==="http"?503:200;return res.end("CANARY")
       }else throw Error("wrong API path")
       res.end(JSON.stringify(doc))
     }
     proxy=createServer((req,res)=>{
       assert.equal(req.method,"GET")
       if(mode)return observe(req.url,res)
       assert.equal(req.url,"/apis/apps/v1/namespaces/demo/deployments/api")
       res.end(snapshot)
     })
     await new Promise(done=>proxy.listen(0,"127.0.0.1",done))
     const workload=JSON.stringify({namespace:"demo",name:"api",container:"app",repository:"registry.test/demo",port:proxy.address().port})
     const change={actions:["update"],before:{manifest:old},after:{manifest:deploy(hash(artifact))}}
     const plan={format_version:"1.2",resource_changes:[{address:"kubernetes_manifest.api",mode:"managed",type:"kubernetes_manifest",change}]}
     const raw=JSON.stringify(plan)


     const {mkdir}=await import("node:fs/promises")
     const {generateKeyPairSync}=await import("node:crypto")
     const dir=join(profile,"demo")
     const init=["ru","release","init","--project","demo","--build-root",profile]
     execFileSync(binary,init,{cwd:profile,windowsHide:true})
     assert.throws(()=>execFileSync(binary,init,{cwd:profile,windowsHide:true,stdio:"ignore"}))
     const template=JSON.parse(await readFile(join(dir,"job.json.example"),"utf8"))
     await mkdir(join(dir,"used"),{recursive:true})
     const git=(...args)=>execFileSync("git",args,{cwd:dir,windowsHide:true,encoding:"utf8"})
     git("init","-q")
     await writeFile(join(dir,"plan.json"),raw)
     git("add","plan.json")
     git("-c","user.name=Test","-c","user.email=test@example.invalid","-c","commit.gpgsign=false","-c","core.hooksPath=empty-hooks","commit","-qm","fixture")
     const commit=git("rev-parse","HEAD").trim()
     const pair=generateKeyPairSync("ed25519")

     async function publish(run){
       const job={...template,run,sha:commit}
       for(const [name,value] of Object.entries({"job.json":JSON.stringify(job),"expected.json":JSON.stringify({...job,digest:"sha256:"+hash(artifact)}),"trusted.pem":pair.publicKey.export({type:"spki",format:"pem"}),"workload.json":workload,artifact}))await writeFile(join(dir,name),value)
       const signed=execFileSync(binary,["ru","sign-build","job.json","artifact"],{cwd:dir,windowsHide:true,input:pair.privateKey.export({type:"pkcs8",format:"pem"})})
       await writeFile(join(dir,"signed.json"),signed)
     }
     await publish("11")

     const {promisify}=await import("node:util")
     const runCLI=promisify((await import("node:child_process")).execFile)
     const collect=await runCLI(binary,["tasks","collect","--project","demo","--build-root",profile,"--repo",dir,"--target","lab"],{windowsHide:true,encoding:"utf8"})
     const {state_sha256:state,fingerprint:sha}=JSON.parse(collect.stdout)
     assert.equal(state,hash(await readFile(join(dir,"state"))))
     assert.equal(sha,hash(["iac-plan-v1","demo","lab",state,hash(raw)].join("/")))
     const preflight=await runCLI(binary,["tasks","preflight","--project","demo","--build-root",profile],{windowsHide:true,encoding:"utf8"})
     assert.equal(preflight.stdout.trim(),sha)
     await evaluate("document.querySelector('#action').value='iac-plan';true")
     await evaluate("document.querySelector('#sha').value="+JSON.stringify(sha)+";true")
     await click("submit")
     await until("document.querySelector('#tasks').textContent.includes('pending')")
     await click("disconnect");assert(await evaluate("!document.querySelector('#past').textContent"))
     await login(reviewer)
     assert(await evaluate("document.querySelector('#inspect').hidden && document.querySelector('#submit').hidden && !document.querySelector('#pending').hidden"))
     await click("pending")
     await until("document.querySelector('#pending').hasAttribute('aria-current')")
     await click("allTasks")
     await until("document.querySelector('#allTasks').hasAttribute('aria-current')")
     await until("document.querySelector('.proof')?.textContent.includes('Broker checked signature')")
     assert(await evaluate("document.querySelector('.proof').textContent.includes("+JSON.stringify(commit)+")"))
     assert(await evaluate("document.querySelector('.approve').disabled"))
     await click("lang")
     await until("document.querySelector('.proof')?.textContent.includes('Брокер проверил подпись')")
     await click("lang")
     const setField=(n,value)=>evaluate("(()=>{const el=document.querySelectorAll('#tasks input')["+n+"];el.value="+JSON.stringify(value)+";el.dispatchEvent(new Event('input'));return true})()")
     const choose=text=>evaluate("(()=>{const el=document.querySelector('#tasks input[type=file]'),d=new DataTransfer();d.items.add(new File(["+JSON.stringify(text)+"],'plan.json'));el.files=d.files;el.dispatchEvent(new Event('change'));return true})()")
     await setField(1,"lab")
     await setField(2,state)
     await setField(3,sha)
     assert(await evaluate("document.querySelector('.approve').disabled"))
     await choose(raw)
     await until("!document.querySelector('.approve').disabled")
     assert(await evaluate("document.querySelector('.evidence').textContent.includes('update') && document.querySelector('.proof').textContent.includes('demo/api/app') && !document.body.textContent.includes('CANARY') && !document.body.textContent.includes('456789') && document.documentElement.scrollWidth<=innerWidth"))
     await choose(raw+" ")
     await until("document.querySelector('.evidence').textContent.includes('mismatch')")
     assert(await evaluate("document.querySelector('.approve').disabled"))
     await choose(raw)
     await until("!document.querySelector('.approve').disabled")
     await setField(2,hash("changed"))
     await until("document.querySelector('.evidence').textContent.includes('mismatch')")
     assert(await evaluate("document.querySelector('.approve').disabled"))
     await setField(2,state)
     await until("!document.querySelector('.approve').disabled")
     await evaluate("document.querySelector('.approve').click();true")
     await until("document.querySelector('#tasks').textContent.includes('queued')")
     const worker=spawn(binary,["tasks","runner","--server",base,"--project","demo","--action","iac-plan","--target","lab","--state-sha256",state,"--reviewed"],{windowsHide:true,env:{...process.env,OPENDEVOPS_RUNNER_TOKEN:runner},stdio:["pipe","ignore","inherit"]})
     const finished=once(worker,"exit")
     worker.stdin.end(raw)
     assert.equal((await finished)[0],0)
     await until("document.querySelector('#tasks').textContent.includes('clear')")
     assert(await evaluate("document.querySelector('#events').textContent.includes('leased') && !document.body.textContent.includes('CANARY')"))
     await click("disconnect")
     assert(await evaluate("!document.querySelector('#tasks').textContent"))
     await login()
     await writeFile(join(dir,"post.json"),JSON.stringify({service:"api",port:80,revision:2,maxRestarts:1}))
     const srePolicy={environment:"lab",workload:"api",pod:"api-0",incident:"release",revision:1}
     await writeFile(join(dir,"sre.json"),JSON.stringify({...srePolicy,namespace:"demo",severity:"critical",rounds:1,intervalSeconds:10,cooldownSeconds:60}))
     await writeFile(join(dir,"sre-frame.json"),JSON.stringify({...srePolicy,http:502,ready:false,frame:{at:new Date().toISOString(),namespace:"demo",alerts:[]}}))
     execFileSync(binary,["alerts","loop","--project","demo","--build-root",profile,"--run"],{windowsHide:true})
     await click("sre")
     await until("document.querySelector('#output').textContent.includes('review_readiness_and_service_diff_dry_run')")
     await click("lang")
     assert(await evaluate("document.querySelector('#output').textContent.includes('degraded')"))
     await click("lang")
     await writeFile(join(dir,"incident.log"),"CrashLoopBackOff CANARY")
     await writeFile(join(dir,"followup.log"),"CrashLoopBackOff")
     await evaluate("document.querySelector('#command').value='history; whoami';true")
     await click("runRead")
     assert(await evaluate("!document.querySelector('#output').textContent.includes('whoami') && !document.querySelector('#output').textContent.includes('tasks')"))
     await evaluate("document.querySelector('#command').value='investigate';true")
     await click("runRead")
     await until("document.querySelector('#output').textContent.includes('persistent') && document.querySelector('#output').textContent.includes('POD001')")
     assert(await evaluate("/Repeated signal|Повторный сигнал/.test(document.querySelector('#output').textContent)"))
     assert(await evaluate("!document.querySelector('#output').textContent.includes('CANARY') && document.documentElement.scrollWidth<=innerWidth"))
     for(const label of ["Preview","Предпросмотр"]){
       await click("trace")
       await until("document.querySelector('#chain').textContent.includes('invalid_policy') && document.querySelector('#chain').textContent.includes('"+label+"')")
       await click("lang")
     }
     mode="healthy"
     await click("report")
     await until("document.querySelector('#result').textContent.includes('Observed healthy')")
     await click("lang")
     assert(await evaluate("document.querySelector('#result').textContent.includes('сервис доступен') && !document.body.textContent.includes('CANARY')"))
     await click("lang")
     for(const [test,reason] of Object.entries({arch:"platform_unverified",stale:"stale_revision",drift:"digest_mismatch",empty:"endpoint_count",http:"http_degraded",restart:"restart_budget",healthy:"observed"})){
       mode=test
       await click("report")
       await until("document.querySelector('#result').textContent.includes("+JSON.stringify('· '+reason+' ·')+")")
     }
     mode=""
     await evaluate("document.querySelector('#action').value='iac-plan';true")
     await evaluate("document.querySelector('#sha').value="+JSON.stringify(sha)+";true")
     await click("submit")
     await until("document.querySelector('#tasks').textContent.includes('Run already used')")
     await click("disconnect")
     await publish("12")
     await login()
     await until("document.querySelector('#tasks').textContent.includes('clear')")
     await evaluate("document.querySelector('#sha').value="+JSON.stringify(sha)+";true")
     await click("submit")
     await until("!!document.querySelector('#tasks button')")
     await evaluate("document.querySelector('#tasks button').click();true")
     await until("document.querySelector('#tasks').textContent.includes('cancelled')")
     await click("disconnect")
     const epochLab=await (await fetch(base+"/epoch")).text()
     for(const adapter of ["helm","compose","terraform","tofu","ansible","kind"]){
     const extra=adapter==="kind"?[]:[adapter,"10",hash("source"),hash("render")]
     const propose=await fetch(base+"/v1/demo/lab-propose",{method:"POST",headers:{"Content-Type":"application/json",Authorization:"Bearer "+operator,"X-Request-ID":epochLab.trim()+"."+Math.floor(Date.now()/1000)+"."+secret().slice(0,32)},body:JSON.stringify(["repair",crypto.randomUUID(),crypto.randomUUID(),"10",hash("fixture"),secret().slice(0,32),...extra])})
     assert.equal(propose.status,200)
     }
     await login(reviewer)
     for(const lang of ["ru","en"]){
       if(await evaluate("document.documentElement.lang")!==lang)await click("lang")
       await until("document.querySelector('.labdiff')?.textContent.includes('8081') && document.querySelector('.labdiff').textContent.includes('od-probe/deployment/api') && document.querySelector('#tasks').textContent.includes('od-helm/release/api') && ['odcompose/service/api','terraform/local/terraform_data.probe','tofu/local/terraform_data.probe','ansible/localhost/probe.port'].every(x=>document.querySelector('#tasks').textContent.includes(x)) && document.querySelector('#tasks').textContent.includes('"+hash("render")+"')")
     }
     await evaluate("document.querySelector('.labapprove').click();true")
     await until("document.querySelector('.labdiff')?.parentNode.textContent.includes('queued')")
     await click("disconnect")
     {
     await cdp("Emulation.setDeviceMetricsOverride",{width:1280,height:900,deviceScaleFactor:1,mobile:false})
     // Fresh signed synthetic export in the isolated browser profile.
     const snapshot=JSON.parse(await readFile("examples/cloud/release-check.json","utf8"))
     const job={...snapshot.build,run:String(snapshot.build.run),issuer:"local-test"}
     delete job.digest
     const signedDigest="sha256:"+hash(artifact)
     const scoped=JSON.parse(JSON.stringify(snapshot).replaceAll(snapshot.build.digest,signedDigest))
     scoped.ci.pages[0].workflow_runs[0].status="success"
     scoped.evidence.cluster.folderId="f".repeat(20)
     scoped.evidence.cluster.secret="CANARY"
     const {provider,cluster,context,namespace,deployment,container}=scoped.scope
     const target={provider,cluster,context,namespace,deployment,container,owner:scoped.evidence.cluster.folderId,uid:"d",server:scoped.evidence.server}
     for(const [name,obj] of Object.entries({"job.json":job,"expected.json":{...job,digest:signedDigest},"regional.json":target,"export.json":scoped,"inventory.json":[{nodeGroups:scoped.evidence.groups}]}))
       await writeFile(join(dir,name),JSON.stringify(obj))
     await writeFile(join(dir,"signed.json"),execFileSync(binary,["ru","sign-build","job.json","artifact"],{cwd:dir,windowsHide:true,input:pair.privateKey.export({type:"pkcs8",format:"pem"})}))
     await login()
     assert(await evaluate("(()=>{const b=document.querySelector('#trace');b.click();b.click();return document.querySelector('#chain').hidden})()"))
     await click("trace")
     await until("document.querySelector('#chain').textContent.includes('pods.image · ok') && document.querySelector('#chain').textContent.includes('build.provenance · ok')")
     assert(await evaluate("!document.body.textContent.includes('CANARY')"))
     await click("lang")
     assert(await evaluate("document.querySelector('#chain').textContent.includes('Данные согласуются') || document.querySelector('#chain').textContent.includes('Evidence agrees')"))
     await writeFile(join(dir,"regional.json"),JSON.stringify({...target,namespace:"other"}))
     await click("trace")
     await until("document.querySelector('#chain').textContent.includes('scope_mismatch')")
     await click("disconnect")
     assert(await evaluate("!document.querySelector('#chain').textContent && !document.querySelector('#output').textContent"))
     await login()
     await evaluate("document.querySelector('#trace').click();document.querySelector('#disconnect').click();true")
     await login(reviewer)
     assert(await evaluate("document.querySelector('#terminal').hidden && !document.querySelector('#chain').textContent"))
     await click("disconnect")
     await login()
     const revoked=await evaluate("(async()=>{const epoch=await (await fetch('/epoch')).text();return (await fetch('/v1/demo/revoke-sessions',{method:'POST',headers:{'Content-Type':'application/json',Authorization:'Bearer '+"+JSON.stringify(operator)+",'X-Request-ID':epoch+'.'+Math.floor(Date.now()/1000)+'.'+crypto.randomUUID().replaceAll('-','')},body:'[]'})).status})()")
     assert.equal(revoked,200)
     await click("reload")
     await until("document.querySelector('#session').hidden && !document.querySelector('#tasks').textContent")
     console.log("PASS signed offline operator trace, cancel, scope conflict and disconnect")
     }
     console.log("PASS loopback tasks: post-report and degraded signals, collected signed Git fixture, replay refusal, RU/EN, local Deployment GET, mobile, masked diff, altered input/state refusal, runner, stream, history, reconnect, cancellation")
   }finally{proxy?.close();api.kill()}
 }
 // Optional sibling OPSMITH build: test product links without contacting production.
 if(process.env.OPSMITH_PREVIEW_DIR){
   const siteRoot=resolve(process.env.OPSMITH_PREVIEW_DIR)
   const site=createServer(async(req,res)=>{
     try{
       let path=resolve(siteRoot,"."+new URL(req.url,"http://localhost").pathname)
       if(!path.startsWith(siteRoot+sep)&&path!==siteRoot)throw Error()
       if(req.url.endsWith("/"))path=join(path,"index.html")
       res.writeHead(200,{"Content-Type":mime[extname(path)]||"application/octet-stream"})
       res.end(await readFile(path))
     }catch{res.end()}
   })
   await new Promise(r=>site.listen(0,"127.0.0.1",r))
   try{
     const siteOrigin="http://127.0.0.1:"+site.address().port
     for(const locale of ["","en/"]){
       await cdp("Emulation.setDeviceMetricsOverride",{width:1366,height:900,deviceScaleFactor:1,mobile:false})
       await cdp("Page.navigate",{url:siteOrigin+"/"+locale})
       await until("document.readyState==='complete' && document.querySelector('.app-launch img')?.naturalWidth>0")
       assert.equal(await evaluate("document.querySelector('.app-launch').href"),"https://app.opsmith.ru/"+locale+"cli/")
       if(process.env.BRAND_PREVIEW_DIR){
         const shot=await cdp("Page.captureScreenshot",{format:"png"})
         await writeFile(join(process.env.BRAND_PREVIEW_DIR,"opsmith-"+(locale?"en":"ru")+".png"),Buffer.from(shot.data,"base64"))
       }
       await cdp("Emulation.setDeviceMetricsOverride",{width:375,height:812,deviceScaleFactor:1,mobile:true})
       await cdp("Page.navigate",{url:siteOrigin+"/"+locale})
       await until("document.readyState==='complete' && document.querySelector('.app-launch img')?.naturalWidth>0")
       await sleep(250)
       const layout=await evaluate("({width:document.documentElement.scrollWidth, viewport:innerWidth, bounds:document.querySelector('.app-launch').getBoundingClientRect().toJSON()})")
       console.log("OPSMITH mobile layout",JSON.stringify(layout))
       if(process.env.BRAND_PREVIEW_DIR){const shot=await cdp("Page.captureScreenshot",{format:"png"});await writeFile(join(process.env.BRAND_PREVIEW_DIR,"opsmith-"+(locale?"en":"ru")+"-mobile.png"),Buffer.from(shot.data,"base64"))}
       assert(layout.width<=375 && layout.bounds.left>=0 && layout.bounds.right<=375,"OPSMITH mobile overflow")
       assert(await evaluate("document.querySelector('.nav-burger').getBoundingClientRect().right<=375"),"mobile menu control overflow")
       await evaluate("document.querySelector('.nav-burger').click();true")
       assert(await evaluate("!document.querySelector('#mobile-menu').hidden && !!document.querySelector('#mobile-menu .app-nav img').naturalWidth"),"mobile brand navigation")
     }
     console.log("PASS OPSMITH localized brand links and mobile")
   }finally{site.close()}
 }
 console.log("PASS browser CLI: RU/EN, WASM help/version/demo, file import, unsupported command, error, history, reset, mobile and navigation");
}finally{
 socket?.close();proc.kill();server.close();
 await sleep(500);
 try{await rm(profile,{recursive:true,force:true})}catch{}
}
