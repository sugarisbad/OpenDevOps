// Run after scripts/build_web.py: node scripts/test_web_cli.mjs
// Requires Node 22+ and Chrome/Chromium. BROWSER may specify executable.
import {spawn} from "node:child_process";
import {createServer} from "node:http";
import {readFile,mkdtemp,rm} from "node:fs/promises";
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
 await run("version","2.8.1");
 await run("demo ci","failed");
 await run("demo terraform","replace");
 await run("demo ansible","failed");
 await run("demo review","findings");
 await run("ssh example","unsupported browser command");
 await evaluate(`(()=>{const dt=new DataTransfer();dt.items.add(new File(['Warning CrashLoopBackOff: OOMKilled'],'sample.log'));const x=document.querySelector('#attach');x.files=dt.files;x.dispatchEvent(new Event('change'));return true})()`)
 await until("document.querySelector('#filelist').textContent.includes('f1')")
 await run("diagnose f1","findings");
 await run("ci f1","jobs");
 await run("ci missing","file alias not attached");
 await evaluate(`document.querySelector('#command').dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowUp'}));true`);
 assert.equal(await evaluate("document.querySelector('#command').value"),"ci missing");
 await evaluate("document.querySelector('#reset').click();true");
 assert(!(await evaluate("document.querySelector('#filelist').textContent.includes('f1')")));
 await cdp("Page.navigate",{url:origin+"/en/cli/"})
 await until("document.documentElement.lang==='en' && document.readyState==='complete' && !!document.querySelector('#commandForm')")
 await cdp("Emulation.setDeviceMetricsOverride",{width:375,height:812,deviceScaleFactor:1,mobile:true})
 assert(await evaluate("document.documentElement.scrollWidth <= 375"),"mobile horizontal overflow")
 await run("version","Browser WASM")
 await cdp("Page.navigate",{url:origin+"/"})
 await until("!!document.querySelector('#browser_cli')")
 assert.equal(await evaluate("document.querySelector('#browser_cli').pathname"),"/cli/")
 console.log("PASS browser CLI: RU/EN, WASM help/version/demo, file import, unsupported command, error, history, reset, mobile and navigation");
}finally{
 socket?.close();proc.kill();server.close();
 await sleep(500);
 try{await rm(profile,{recursive:true,force:true})}catch{}
}
