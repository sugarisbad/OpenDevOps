// Disposable GitHub-hosted Linux only. No external issuer or credentials.
import {createServer} from "node:https"
import {execFileSync,spawn} from "node:child_process"
import {readFile,writeFile,mkdtemp} from "node:fs/promises"
import {createHash,generateKeyPairSync,randomBytes,sign,X509Certificate} from "node:crypto"
import {once} from "node:events"
import {join,resolve} from "node:path"
import assert from "node:assert/strict"
import {setTimeout as sleep} from "node:timers/promises"
assert.equal(process.env.RUNNER_ENVIRONMENT,"github-hosted")
assert.equal(process.platform,"linux")
const root=await mkdtemp(join(process.env.RUNNER_TEMP,"sso-"))
const cert=join(root,"tls.crt"),key=join(root,"tls.key"),policy=join(root,"members.json")
execFileSync("openssl",["req","-x509","-newkey","rsa:2048","-nodes","-days","1","-subj","/CN=loopback","-addext","subjectAltName=IP:127.0.0.1,IP:127.0.0.2","-keyout",key,"-out",cert],{stdio:"ignore"})
const hash=(b,fmt="hex")=>createHash("sha256").update(b).digest(fmt)
const pin=hash(new X509Certificate(await readFile(cert)).publicKey.export({type:"spki",format:"der"}),"base64")
const pair=generateKeyPairSync("rsa",{modulusLength:2048})
const secret=randomBytes(32).toString("hex")
const encode=x=>Buffer.from(JSON.stringify(x)).toString("base64url")
let broker,chrome,socket,base,challenge,nonce,code,active=true
const idp=createServer({cert:await readFile(cert),key:await readFile(key)},async(req,res)=>{
 const u=new URL(req.url,issuer)
 const send=v=>{res.setHeader("Content-Type","application/json");res.end(JSON.stringify(v))}
 if(u.pathname==="/authorize"){
  const q=u.searchParams
  assert.equal(q.get("redirect_uri"),base+"/oidc/callback")
  assert.equal(q.get("code_challenge_method"),"S256")
  nonce=q.get("nonce");challenge=q.get("code_challenge");code=randomBytes(16).toString("hex")
  res.writeHead(303,{Location:base+"/oidc/callback?code="+code+"&state="+q.get("state")});res.end();return
 }
 if(u.pathname==="/jwks")return send({keys:[{...pair.publicKey.export({format:"jwk"}),alg:"RS256",use:"sig",kid:"fixture"}]})
 if(!["/token","/introspect"].includes(u.pathname)){res.writeHead(404);res.end();return}
 assert(req.headers.authorization==="Basic "+Buffer.from("demo:"+secret).toString("base64"))
 let raw="";for await(const b of req)raw+=b
 const params=new URLSearchParams(raw),now=Math.floor(Date.now()/1000)
 if(u.pathname==="/introspect")return send({active:active&&params.get("token")==="synthetic",sub:"A",iss:issuer,client_id:"demo",exp:now+180})
 assert(params.get("code")===code&&code&&hash(params.get("code_verifier"),"base64url")===challenge)
 code=null
 const body=encode({alg:"RS256",kid:"fixture"})+"."+encode({iss:issuer,aud:"demo",sub:"A",iat:now,exp:now+180,nonce})
 send({id_token:body+"."+sign("sha256",Buffer.from(body),pair.privateKey).toString("base64url"),token_type:"Bearer",access_token:"synthetic"})
})
idp.listen(0,"127.0.0.2");await once(idp,"listening")
const issuer="https://127.0.0.2:"+idp.address().port
try{
 const members=["operator","approver","admin"].map((role,i)=>({role,subject:"ABC"[i],principal:"user-"+role}))
 await writeFile(policy,JSON.stringify({issuer,client:"demo",tenant:"org",project:"org-demo",members}))
 broker=spawn(resolve("./opendevops"),["tasks","serve","--listen","127.0.0.1:0","--journal",join(root,"audit"),"--init-journal","--oidc",policy,"--tls-cert",cert,"--tls-key",key],{env:{SSL_CERT_FILE:cert,OPENDEVOPS_OIDC_SECRET:secret},stdio:["pipe","pipe","inherit"]})
 broker.stdin.end(["operator","approver","admin","runner"].map(r=>"org-demo "+r+" "+hash(randomBytes(32))+" user-"+r).join("\n"))
 base=(await once(broker.stdout,"data"))[0].toString().trim()
 const profile=join(root,"chrome")
 chrome=spawn("google-chrome",["--headless=new","--no-first-run","--disable-background-networking","--no-proxy-server","--ignore-certificate-errors-spki-list="+pin,"--user-data-dir="+profile,"--remote-debugging-port=0","about:blank"],{stdio:"ignore"})
 let port
 for(let i=0;i<300&&!port;i++){try{port=(await readFile(join(profile,"DevToolsActivePort"),"utf8")).split("\n")[0]}catch{await sleep(100)}}
 assert(port)
 const tabs=await (await fetch("http://127.0.0.1:"+port+"/json/list")).json()
 socket=new WebSocket(tabs.find(t=>t.type==="page").webSocketDebuggerUrl)
 await once(socket,"open")
 let id=0
 function cdp(method,params={}){
  return new Promise(resolve=>{
   socket.onmessage=e=>{const msg=JSON.parse(e.data);if(msg.method==="Network.responseReceived"){const r=msg.params.response;console.log("TLS fixture",new URL(r.url).pathname,r.status)};if(msg.id===id)resolve(msg.result)}
   socket.send(JSON.stringify({id:++id,method,params}))
  })
 }
 async function js(expression){return (await cdp("Runtime.evaluate",{expression,returnByValue:true}))?.result?.value}
 async function until(expr){for(let i=0;i<100;i++){if(await js(expr))return;await sleep(100)}throw Error("panel condition failed: "+expr)}
 await cdp("Network.enable")
 await cdp("Emulation.setDeviceMetricsOverride",{width:375,height:720,deviceScaleFactor:1,mobile:true})
 await cdp("Page.navigate",{url:base+"/"})
 await until("document.querySelector('#sso')?.hidden===false")
 await js("document.querySelector('#sso').click()")
 await until("document.querySelector('#scope')?.textContent==='org-demo / operator'")
 assert(await js("!document.cookie&&!localStorage.length&&!sessionStorage.length&&!location.search&&document.documentElement.scrollWidth<=375"))
 await js("document.querySelector('#lang').click()")
 active=false
 await js("document.querySelector('#reload').click()")
 await until("document.querySelector('#session').hidden && !document.querySelector('#scope').textContent")
 console.log("PASS TLS OIDC code exchange, mobile RU/EN, no JS tokens, introspection revocation")
}finally{socket?.close();chrome?.kill();broker?.kill();idp.close()}
