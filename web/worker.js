// Load the entire engine before accepting any user input.
importScripts('/wasm_exec.js')
const go = new Go()
async function start() {
  const [res,examples] = await Promise.all([
    fetch('/engine.wasm'),
    fetch('/examples.json').then(r=>r.json()).catch(()=>null)
  ])
  if (!res.ok) throw Error()
  const {instance} = await WebAssembly.instantiateStreaming(res, go.importObject)
  go.run(instance).then(() => postMessage({failed:true}))
  onmessage = ({data}) => postMessage(JSON.parse(openDevOps(JSON.stringify(data))))
  postMessage({ready:true,examples})
}
start().catch(() => postMessage({failed:true}))
