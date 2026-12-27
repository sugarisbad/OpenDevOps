'use strict'
const $ = id => document.getElementById(id)
const en = document.documentElement.lang === 'en'
if ((!en && location.hash === '#en') || (en && location.hash === '#ru')) {
  location.replace($('language').href)
}
const t = (ru, english) => en ? english : ru
const docs = page => `https://github.com/sugarisbad/OpenDevOps/blob/develop/3.0/docs/${page}${en ? '' : '.ru'}.md`
const tools = JSON.parse($('pages').textContent)
const tabs = Array.from($('tools').children)
const providers = {
  aws:['AWS','123456789012','us-east-1'], gcp:['Google Cloud','example-lab-123','us-central1-a'],
  azure:['Azure','11111111-2222-3333-4444-555555555555','eastus'],
  selectel:['Selectel','0123456789abcdef0123456789abcdef','ru-3'],
  vk:['VK Cloud','0123456789abcdef0123456789abcdef','RegionOne'],
  yc:['Yandex Cloud','abcdefghij1234567890','ru-central1-a']
}
const node = (tag,text) => {
  const el = document.createElement(tag)
  el.textContent = text
  return el
}
function link(label, url) {
  const a = node('a',label)
  a.href = url
  a.target = '_blank'
  a.rel = 'noopener noreferrer'
  return a
}
const paths = {
  infra:'M12 2 3 7v10l9 5 9-5V7z M3 7l9 5 9-5M12 12v10',
  ci:'M6 3a3 3 0 1 0 .01 0M6 15a3 3 0 1 0 .01 0M6 9v6M18 15a3 3 0 1 0 .01 0M18 15v-3a6 6 0 0 0-6-6H9',
  cluster:'M12 2 3 7l9 5 9-5z M3 12l9 5 9-5M3 17l9 5 9-5',
  plan:'M2 3l6 3v7l-6-3zM10 7l5 2.5v7L10 14zM17 9.5 22 7v7l-5 2.5zM10 16l5 2.5V23L10 20.5z',
  book:'M12 6C8 3 5 3 2 4v15c3-1 6-1 10 2 4-3 7-3 10-2V4c-3-1-6-1-10 2v15',
  terminal:'M4 5l7 7-7 7M13 19h8',
  reset:'M4 10a8 8 0 1 1 1 7M4 4v6h6',
  lock:'M6 10h12q2 0 2 2v8q0 2-2 2H6q-2 0-2-2v-8q0-2 2-2M7 10V7a5 5 0 0 1 10 0v3M12 15v2',
  download:'M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4',
  play:'M6 3l14 9-14 9z'
}
function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg','svg')
  svg.setAttribute('class','icon')
  svg.setAttribute('viewBox','0 0 24 24')
  svg.setAttribute('aria-hidden','true')
  const path = document.createElementNS(svg.namespaceURI,'path')
  path.setAttribute('d',paths[name])
  svg.append(path)
  return svg
}
document.documentElement.lang = en ? 'en' : 'ru'
$('manual').append(icon('book'),node('span',t('Инструкции','Manual')))
$('manual').ariaLabel = t('Инструкции','Manual')
$('manual').href = docs('README')
$('tools').ariaLabel = t('Инструменты','Tools')
$('cli').prepend(icon('terminal'))
$('privacy').append(icon('lock'),t('Ваши файлы остаются в браузере','Your files stay in this browser'))
$('resetButton').className = 'secondary'
$('resetButton').append(icon('reset'),t('Сбросить','Reset'))
$('example').append(icon('play'),t('Заполнить пример','Fill example'))
$('example').onclick = loadExample
$('reopen').append(icon('terminal'),t('Открыть OpenDevOps','Open OpenDevOps'))
function describeButton(id, label) {
  $(id).title = label
  $(id).setAttribute('aria-label', label)
}
describeButton('closeWindow',t('Скрыть окно','Hide window'))
function windowState(state) {
  const closed = state === 'closed', mini = state === 'mini', large = state === 'large'
  $('terminal').hidden = closed
  $('reopen').hidden = !closed
  $('session').hidden = mini
  document.body.classList.toggle('zoomed',large)
  $('zoom').setAttribute('aria-pressed',String(large))
  const label = mini ? t('Восстановить окно','Restore window') : t('Свернуть окно','Minimize window')
  describeButton('minimize',label)
  describeButton('zoom',large ? t('Обычный размер','Restore size') : t('Развернуть окно','Maximize window'))
}
$('minimize').onclick = () => windowState($('session').hidden ? 'normal' : 'mini')
$('zoom').onclick = () => windowState(document.body.classList.contains('zoomed') ? 'normal' : 'large')
$('closeWindow').onclick = () => { windowState('closed'); $('reopen').focus() }
$('reopen').onclick = () => { windowState('normal'); $('minimize').focus() }
document.addEventListener('keydown', e => {
  if(e.key === 'Escape' && document.body.classList.contains('zoomed')) windowState('normal')
})
windowState('normal')
let mode = 'infra', worker, ready = false, busy = false, url, generation = 0, presets
const selected = group => $(group)?.querySelector('input:checked')?.value
function progress() {
  if (!ready) return t('Запускаем OpenDevOps…','Starting OpenDevOps…')
  if (mode !== 'infra') return busy ? t('Проверяем файлы…','Checking files…') :
    $('report').hidden ? t('Ждём файлы для проверки','Waiting for files') : t('Проверка завершена','Analysis complete')
  const cloud = selected('cloud')
  if (busy) return cloud === 'yc' ? t('Считаем стоимость…','Estimating cost…') : t('Собираем архив…','Building archive…')
  if (!$('report').hidden) return cloud === 'yc' ? t('План составлен','Preview complete') : t('Архив собран','ZIP ready to download')
  return `local / ${providers[cloud]?.[0] || 'OpenDevOps'} / ${selected('mode') === 'k3s' ? 'K3s' : 'Kubernetes'}`
}
function clearResult() {
  generation++
  if (url) URL.revokeObjectURL(url)
  $('download').removeAttribute('href')
  $('report').hidden = true
  $('output').replaceChildren()
  $('error').textContent = ''
  if (ready) state()
}
function state(text) {
  $('submit').disabled = !ready || busy
  $('fields').inert = busy
  const demo = $('overview').querySelector('button')
  if (demo) demo.disabled = busy || !ready
  $('example').hidden = !presets || mode !== 'infra'
  $('example').disabled = busy || !ready
  $('status').dataset.state = text ? 'error' : busy || !ready ? 'wait' : 'ready'
  $('status').textContent = text || progress()
}
function start() {
  worker?.terminate()
  busy = ready = false
  state()
  worker = new Worker('/worker.js')
  const current = worker
  const failed = () => {
    if (worker !== current) return
    ready = busy = false
    state(t('Не удалось запустить OpenDevOps','OpenDevOps failed to start'))
    $('error').textContent = t('Нажмите «Сбросить» для повторной загрузки или скачайте CLI.','Select Reset to retry or download the CLI.')
  }
  worker.onerror = failed
  worker.onmessage = ({data}) => {
    if (worker !== current) return
    // CI reports use a numeric "failed" job count.
    if (data.failed === true) return failed()
    if (data.ready) { ready = true; presets = data.examples }
    busy = false
    if (data.error) $('error').textContent = explain(data.error)
    else if (!data.ready) result(data)
    state(data.error ? t('Проверьте данные','Check your inputs') : '')
  }
}
function explain(error) {
  if (en || mode !== 'infra') return error
  if (error.includes('IPv4')) return 'Укажите один публичный IPv4-адрес с маской /32, например 203.0.113.10/32.'
  if (error.includes('cluster name')) return 'Начните имя с латинской буквы. Используйте строчные буквы, цифры и дефисы. Последний символ должен быть буквой или цифрой.'
  if (error.includes('folder ID')) return 'Проверьте имя профиля yc и ID каталога. В ID должно быть 20 строчных латинских букв или цифр.'
  if (error.includes('version') || error.includes('release')) return selected('mode') === 'k3s'
    ? 'Укажите полный тег версии K3s, например v1.34.3+k3s1.' : 'Укажите версию Kubernetes в формате 1.34.'
  if (error.includes('AWS account')) return ({
    aws:'Проверьте номер аккаунта AWS (12 цифр) и регион.',
    gcp:'Проверьте ID проекта Google Cloud и зону, например us-central1-a.',
    azure:'Проверьте UUID подписки Azure и регион, например eastus.'
  })[selected('cloud')] || 'Проверьте регион и ID проекта. В ID должно быть 32 символа: цифры и буквы от a до f.'
  return error
}
function field(name, label, value='', type='text', wide=false) {
  const box = node('label',label)
  if (wide) box.className = 'wide'
  if (['account','admin_cidr','folder','profile','version','workers'].includes(name)) box.classList.add('wide-mobile')
  const el = document.createElement(typeof type === 'object' ? 'select' : 'input')
  if (el.tagName === 'SELECT') {
    for (const [k,v] of Object.entries(type)) el.add(new Option(v,k))
  } else {
    el.type = type
    if (type === 'file') el.accept = '.json,application/json'
    if (type === 'number') {el.min = 0; el.max = 1000000}
    if (type === 'text') el.maxLength = 100
  }
  el.required = true
  el.id = name
  el.value = value
  box.append(el)
  $('fields').append(box)
  return el
}
function choices(id, label, options) {
  const group = node('fieldset','')
  group.id = id
  group.className = 'wide choices'
  group.append(node('legend',label))
  const grid = node('div','')
  for (const [value, text] of Object.entries(options)) {
    const item = node('label','')
    const input = document.createElement('input')
    input.type = 'radio'
    input.name = id
    input.value = value
    input.checked = !grid.childElementCount
    const logo = new Image()
    logo.src = `/icons/${value}.svg`
    logo.alt = ''
    item.append(input,logo,node('span',text))
    grid.append(item)
  }
  group.append(grid)
  $('fields').append(group)
  return group
}
function infra() {
  choices('cloud',t('Провайдер','Cloud provider'),Object.fromEntries(Object.entries(providers).map(([k,v])=>[k,v[0]]))).onchange = cloudFields
  choices('mode',t('Тип кластера','Cluster type'),{managed:'Managed Kubernetes',k3s:'K3s'}).onchange = () => {
    const k3s = selected('mode') === 'k3s'
    $('version').value = k3s ? 'v1.34.3+k3s1' : '1.34'
    if ($('control_hourly_cents')) $('control_hourly_cents').disabled = k3s
    topology()
  }
  $('fields').oninput = e => {
    if (['region','workers','node_hourly_cents','control_hourly_cents'].includes(e.target.id)) topology()
  }
  cloudFields()
}
function cloudFields() {
  const cloud = selected('cloud'), yc = cloud === 'yc'
  const k3s = selected('mode') === 'k3s'
  const name = $('name')?.value, workers = $('workers')?.value, version = $('version')?.value, cidr = $('admin_cidr')?.value
  $('fields').querySelectorAll(':scope > label,.count-field').forEach(el => el.remove())
  $('description').textContent = yc ? t('Рассчитайте стоимость до запуска opendevops provision.','Estimate costs before running opendevops provision.') : tools.infra.intro
  $('submit').replaceChildren(icon('terminal'),yc ? t('Рассчитать план','Preview plan') : t('Собрать ZIP','Build ZIP'))
  field('name',t('Имя кластера','Cluster name'),name ?? 'lab-k8s')
  const zones = ['ru-central1-a','ru-central1-b','ru-central1-d']
  field('region',cloud === 'gcp' || yc ? t('Зона','Zone') : t('Регион','Region'),providers[cloud][2],yc ? Object.fromEntries(zones.map(z=>[z,z])) : 'text')
  if (yc) {
    field('profile',t('Профиль yc','yc profile'),'default')
    field('folder',t('ID каталога','Folder ID')).placeholder = providers.yc[1]
  } else {
    field('account',({aws:'AWS Account ID',gcp:'Project ID',azure:'Subscription ID'})[cloud] || 'Project ID').placeholder = providers[cloud][1]
  }
  field('admin_cidr',t('IPv4 администратора /32','Admin IPv4 /32'),cidr).placeholder = '203.0.113.10/32'
  field('version',t('Версия','Version'),version ?? '1.34')
  const count = field('workers',t('Рабочие узлы','Workers'),workers ?? 2,'number')
  count.min = 1
  count.max = 12
  const box = count.parentElement, stepper = node('span','')
  stepper.className = 'stepper'
  box.htmlFor = 'workers'
  const fieldBox = node('div','')
  fieldBox.className = 'count-field'
  box.replaceWith(fieldBox)
  fieldBox.append(box,stepper)
  stepper.append(count)
  for (const dir of [-1,1]) {
    const btn = node('button',dir === 1 ? '+' : '−')
    btn.type = 'button'
    btn.ariaLabel = dir === 1 ? t('Добавить узел','Add worker') : t('Убрать узел','Remove worker')
    btn.onclick = () => {
      count.stepUp(dir)
      count.dispatchEvent(new Event('input',{bubbles:true}))
    }
    if (dir === 1) stepper.append(btn)
    else stepper.prepend(btn)
  }
  if (!yc) {
    field('node_hourly_cents',t('Узел, ¢/час','Node, ¢/hour'),5,'number').min = 1
    field('control_hourly_cents',t('Управление, ¢/час','Control plane, ¢/hour'),10,'number').disabled = k3s
  }
  topology()
}
function loadExample() {
  const cloud = selected('cloud')
  const {spec} = presets[`${cloud}/${selected('mode')}`]
  clearResult()
  for (const [key,value] of Object.entries(spec)) {
    const el = $(key === 'zone' ? 'region' : key)
    if (el?.matches('input,select') && !el.disabled) el.value = value
  }
  topology()
  $('status').textContent = t('Пример из OpenDevOps CLI','OpenDevOps CLI example')
}
function topology() {
  if (!$('workers')) return
  const n = Math.min(12, Math.max(1, Math.trunc(Number($('workers').value))))
  const cloud = selected('cloud'), k3s = selected('mode') === 'k3s'
  const buttons = $('workers').parentElement.querySelectorAll('button')
  buttons[0].disabled = n <= 1
  buttons[1].disabled = n >= 12
  const panel = node('div','')
  panel.className = 'topology'
  const heading = node('div','')
  heading.className = 'diagram-title'
  heading.append(node('h2',t('Схема кластера','Cluster topology')),node('span',`${providers[cloud][0]} / ${$('region').value || '—'}`))
  // Only computed numbers and fixed labels belong in the diagram.
  const visible = Math.min(n,4)
  const unit = (x,y,text,main) => `<g transform="translate(${x} ${y})">
    <g transform="scale(${main?1.12:.9})" color="${main?'#8df1d2':'#82cbd9'}">
      <path d="M-59 35 0 6 59 35 0 64Z" fill="currentColor" opacity=".08"/>
      <path d="M-60 35 0 5 60 35 0 65Z" stroke="currentColor" fill="none" opacity=".42" stroke-dasharray="3 4"/>
      <use href="#rack" y="17"/><use href="#rack"/>
      <path d="M-47 0 0-23 47 0 0 23Z" fill="${main?'url(#surface)':'#23464f'}" stroke="currentColor" stroke-linejoin="round"/>
      ${main ? `<g transform="scale(1 .61)" stroke="#d3fff2" fill="none" stroke-width="2.8">
        <circle r="16"/><circle r="5"/>${Array.from({length:7},(_,i)=>`<path d="M0-5V-21" transform="rotate(${i*360/7})"/>`).join('')}
      </g>` : '<g transform="matrix(.92 .45 -.92 .45 0 0)" fill="currentColor"><path d="M-12-10H-2V0H-12ZM2-10H12V0H2ZM-12 4H-2V14H-12ZM2 4H12V14H2Z"/></g>'}
    </g>
    <text y="${main?-42:80}" text-anchor="middle" fill="#d0ebe9">${text}</text></g>`
  let graph = `<defs>
    <linearGradient id="surface" x2="1" y2="1"><stop stop-color="#297775"/><stop offset="1" stop-color="#16544e"/></linearGradient>
    <g id="rack" stroke="currentColor" stroke-linejoin="round">
      <path d="M-47 0 0-23 47 0V13L0 36-47 13Z" fill="#102c36"/>
      <path d="M-47 0 0 23V36L-47 13Z" fill="currentColor" fill-opacity=".12"/>
      <path d="M0 23 47 0M-37 11l13 6M-17 21l4 2"/>
      <g fill="#9dffdc" stroke="none"><circle cx="37" cy="11" r="2"/><circle cx="30" cy="14.5" r="2"/></g>
    </g></defs>`
  for(let i=0;i<visible;i++) {
    const x = 260+(i-(visible-1)/2)*(visible===2?220:124)
    const route = `M260 123V160H${x}V216`
    graph += `<path d="${route}" fill="none" stroke="#315f66" stroke-width="5"/>
      <path class="route" pathLength="100" d="${route}" fill="none" stroke="#8df1d2" stroke-width="1.5"/>
      <circle cx="${x}" cy="160" r="3" fill="#8df1d2"/>`
    graph += unit(x,219,n>4 && i===3 ? `+${n-3}` : `worker-0${i+1}`,false)
  }
  graph += unit(260,71,k3s?'K3s server':'Control plane',true)
  panel.insertAdjacentHTML('beforeend',`<svg viewBox="0 0 520 320" aria-hidden="true">${graph}</svg>`)
  const price = node('div','')
  price.className = 'price'
  if (cloud === 'yc') {
    $('overview').replaceChildren(heading,panel,node('h2',t('План Yandex Cloud','Yandex Cloud preview')),
      node('p',t('Укажите профиль yc, ID каталога и свой IP. OpenDevOps рассчитает стоимость за 730 часов по тарифам на 13.12.2026. Доступ к облаку для расчёта не нужен.','Enter your yc profile, folder ID and IP. OpenDevOps estimates 730 hours at December 13, 2026 rates. No cloud access is needed.')),
      link(t('Как создать кластер через CLI ↗','Create the cluster with the CLI ↗'),docs('provision')))
    return
  }
  const cents = (n + Number(k3s))*Number($('node_hourly_cents').value)+(k3s ? 0 : Number($('control_hourly_cents').value))
  price.append(node('span',t('Оценка за месяц','Monthly estimate')),node('strong',cents>=0 && Number.isFinite(cents) ? `$${(cents*7.3).toFixed(2)}`:'—'))
  $('overview').replaceChildren(heading,panel,price,node('p',t('Расчёт за 730 часов. Замените ставки из примера на свои. В сумму не входят диски, IP, трафик, балансировщики и налоги.','730 hours at your rates. Replace the sample rates with your own. Excludes storage, IPs, traffic, load balancers and taxes.')),
    link(t('Как применить проект ↗','How to apply the project ↗'),docs('infra')))
}
function diagnostics() {
  const files = {ci:['jobs.json'],plan:['Terraform JSON',t('OpenTofu JSON (необязательно)','OpenTofu JSON (optional)')],cluster:['pods.json','events.json','releases.json']}[mode]
  if (mode === 'cluster') field('namespace','Namespace','default','text',true)
  files.forEach((v,i)=>{field(`doc${i}`,v,'','file',true).required = mode !== 'plan' || i===0})
  $('fields').append(node('small',t('До 10 МиБ на файл, суммарно до 20 МиБ.','Up to 10 MiB per file, 20 MiB in total.')))
  const commands = {ci:'gh run view RUN_ID --json jobs > jobs.json',plan:'terraform show -json PLAN > plan.json\ntofu show -json PLAN > tofu.json',cluster:'kubectl get pods -n NS -o json > pods.json\nkubectl get events -n NS -o json > events.json\nhelm list -n NS -a -o json > releases.json'}
  const demo = node('button',t('Проверить пример','Run example'))
  demo.className = 'secondary'
  demo.prepend(icon('play'))
  demo.type = 'button'
  demo.onclick = () => {
    if (!ready || busy) return
    clearResult()
    $('form').reset()
    if ($('namespace')) $('namespace').value = 'demo'
    const examples = {
      ci:[{jobs:[{name:'build',conclusion:'success'},{name:'deploy',conclusion:'failure',steps:[{name:'helm upgrade',conclusion:'failure'}]}]}],
      plan:[{format_version:'1.2',resource_changes:[{change:{actions:['delete','create']}}]}],
      cluster:[{items:[{metadata:{name:'checkout',uid:'pod-1',namespace:'demo',labels:{'app.kubernetes.io/instance':'shop'}},status:{containerStatuses:[{name:'api',state:{waiting:{reason:'CrashLoopBackOff'}},lastState:{terminated:{reason:'OOMKilled',exitCode:137}}}]}}]},
        {items:[{type:'Warning',reason:'BackOff',involvedObject:{kind:'Pod',namespace:'demo',uid:'pod-1'}}]},[{name:'shop',namespace:'demo',status:'failed',revision:12}]]
    }
    send({kind:mode,documents:examples[mode].map(v=>JSON.stringify(v)),namespace:'demo'}, true)
  }
  $('overview').replaceChildren(node('h2',t('Подготовка файлов','Prepare files')),node('pre',commands[mode]),demo)
}
function pageInfo(k) {
  const page = tools[k]
  const active = tabs.find(a=>a.dataset.tool === k)
  for (const a of tabs) {
    if (a === active) a.setAttribute('aria-current','page')
    else a.removeAttribute('aria-current')
  }
  const path = active.pathname.replace(/^\/en\//,'/')
  const canonical = document.querySelector('link[rel=canonical]')
  canonical.href = active.pathname
  for (const a of document.querySelectorAll('link[hreflang]')) a.href = (a.hreflang === 'en' ? '/en' : '') + path
  $('language').href = (en ? '' : '/en') + path
  document.title = page.title
  document.querySelector('meta[name=description]').content = page.description
  for (const [prop,value] of Object.entries({title:page.title,description:page.description,url:canonical.href})) {
    document.querySelector(`meta[property="og:${prop}"]`).content = value
  }
  const schema = JSON.parse($('schema').textContent)
  $('schema').textContent = JSON.stringify({...schema,name:`OpenDevOps: ${page.tab}`,url:canonical.href,description:page.description})
  $('title').textContent = page.heading
  $('description').textContent = page.intro
  $('question').textContent = page.question
  $('answer').textContent = page.answer
  $('help').href = `https://opsmith.ru/${en ? 'en/' : ''}services/${page.service}/`
  $('help').textContent = page.help + ' ↗'
}
function choose(k) {
  clearResult()
  if (busy || !ready) start()
  mode = k
  pageInfo(k)
  $('submit').hidden = false
  $('submit').textContent = k === 'infra' ? t('Собрать проект','Generate project') : t('Проверить','Analyze')
  $('submit').prepend(icon('terminal'))
  $('fields').replaceChildren()
  $('fields').oninput = null
  if(k === 'infra') infra()
  else diagnostics()
  state()
}
function send(request,demo=false) {
  $('reportTitle').textContent = demo ? t('Результат примера','Example result') : request.kind === 'provision' ? t('План ресурсов','Resource plan') : mode === 'infra' ? t('Файлы проекта','Project files') : t('Результат','Result')
  busy = true
  state()
  worker.postMessage(request)
}
$('form').oninput = clearResult
$('form').onsubmit = async e => {
  e.preventDefault()
  if (busy || !ready) return
  clearResult()
  const id = generation
  if (mode === 'infra') {
    const cloud = selected('cloud')
    const spec = {mode:selected('mode')}
    for (const el of $('fields').querySelectorAll('input[id]:enabled,select')) {
      spec[el.id] = el.type==='number' ? el.valueAsNumber : el.value.trim()
    }
    if (cloud === 'yc') {
      const {region,...yandex} = spec
      return send({kind:'provision',yandex:{...yandex,zone:region}})
    }
    return send({kind:mode,spec:{...spec,cloud}})
  }
  const files = Array.from($('fields').querySelectorAll('input[type=file]'),el=>el.files[0]).filter(Boolean)
  if(files.some(f=>f.size>10*1024**2) || files.reduce((s,f)=>s+f.size,0)>20*1024**2) {
    $('error').textContent = t('Превышен размер файлов.','Files too large.')
    return
  }
  try {
    busy = true
    state()
    const documents = await Promise.all(files.map(f=>f.text()))
    if (generation === id) send({kind:mode,documents,namespace:$('namespace')?.value.trim()})
  } catch {
    if (generation !== id) return
    busy = false
    state()
    $('error').textContent = t('Не удалось прочитать файл.','Could not read the file.')
  }
}
function showPlan(output,data) {
  const amount = data.estimate.match(/^([\d.]+) RUB/)
  if (amount) {
    const price = node('div','')
    price.className = 'price'
    const total = Number(amount[1]).toLocaleString(en?'en-US':'ru-RU',{minimumFractionDigits:2})
    price.append(node('span',t('За месяц с НДС','Per month incl. VAT')),node('strong',`${total} ₽`))
    output.append(price)
  }
  const list = node('ol','')
  for (const step of data.steps) list.append(node('li',[step.key,step.zone].filter(Boolean).join(' · ')))
  const details = node('details','')
  details.append(node('summary',t('Расчёт OpenDevOps CLI','OpenDevOps CLI estimate')),node('pre',data.estimate))
  output.append(list,details,node('p',t('Это предварительный план. Чтобы создать кластер, запустите opendevops provision у себя.','This is a preview. Run opendevops provision locally to create the cluster.')))
}
function result(data) {
  const plan = data.command === 'provision'
  const project = mode==='infra' && !plan
  const output = $('output')
  if (plan) showPlan(output,data)
  else if (project) {
    for(const [name,text] of Object.entries(data.files)) {
      const details = node('details','')
      details.append(node('summary',name),node('pre',text))
      output.append(details)
    }
    output.append(node('p',t('Распакуйте архив и проверьте план перед созданием ресурсов.','Unzip the project and review the plan before creating resources.')),
      node('pre','terraform init\nterraform validate\nterraform plan'))
  } else {
    const summary = node('dl','')
    for(const [key,value] of Object.entries(data)) {
      if (typeof value === 'number') summary.append(node('dt',key),node('dd',value))
    }
    output.append(summary)
    if (mode === 'cluster' && !data.findings?.length && !data.evidence?.length)
      output.append(node('p',t('В этих снимках проблем не найдено.','No issues found in these snapshots.')))
    if(mode === 'cluster' || data.problems?.length || data.terraform) output.append(node('pre',JSON.stringify(data,null,2)))
  }
  const body = project ? Uint8Array.from(atob(data.archive),c=>c.charCodeAt(0)) : JSON.stringify(data,null,2)
  url = URL.createObjectURL(new Blob([body],{type:project?'application/zip':'application/json'}))
  $('download').href = url
  $('download').download = project ? 'opendevops.zip' : plan ? 'yandex-preview.json' : 'report.json'
  $('download').textContent = t('Скачать ','Download ')+(project?'ZIP':'JSON')
  $('download').prepend(icon('download'))
  $('report').hidden = false
  $('reportTitle').focus()
}
for(const a of tabs) {
  const k = a.dataset.tool
  a.prepend(icon(k))
  a.onclick = e => {
    if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey || e.button !== 0) return
    e.preventDefault()
    if (mode === k) return
    history.pushState(null,'',a.pathname)
    choose(k)
  }
}
window.onpopstate = () => {
  const active = tabs.find(a=>a.pathname === location.pathname)
  if (active && active.dataset.tool !== mode) choose(active.dataset.tool)
}
$('resetButton').onclick = () => choose(mode)
window.onpagehide = () => {clearResult(); worker?.terminate(); $('form').reset()}
window.onpageshow = e => {if(e.persisted) location.reload()}
choose($('tools').querySelector('[aria-current]').dataset.tool)
