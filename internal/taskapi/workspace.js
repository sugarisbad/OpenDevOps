// Presentation only. Never fetch data, persist inputs or interpret HTML.
function showInvestigation(box,data,l,connected=false){
  const add=(tag,text)=>{
    const node=document.createElement(tag)
    node.textContent=text
    box.append(node)
  }
const tips={
  provide_incident_log:l('Нет совпадений. Нужны строки с ошибкой и контекстом.','No match. Include error lines and context.'),
  provide_followup_log:l('Добавьте более поздний журнал того же сервиса и повторите анализ.','Add a later log from the same service and run again.'),
  inspect_affected_component:l('Сигнал повторился. Проверьте затронутый компонент.','Signal repeated. Inspect the affected component.'),
  verify_service_health:l('Сигнал не подтверждён. Проверьте доступность сервиса отдельно.','Signal unconfirmed. Check service health separately.'),
  policy_denied:l('Сократите ввод до 64 КиБ и 1024 переносов строк.','Limit input to 64 KiB and 1,024 newlines.')
}
    add('small',l('Гипотеза по правилам','Rule-based hypothesis'))
    add('h3',data.priority ? data.priority+' · '+data.title : l('Недостаточно данных','Insufficient data'))
    if(data.evidence?.length){
      if(connected&&data.evidence.length>30)add('p',l('Первые 30 совпадений','First 30 matches'))
      if(!connected&&data.evidence.length>30)add('p',l('Первые 30 совпадений. Полный список в JSON.','First 30 matches. See JSON for the full list.'))
      add('small',l('Свидетельства','Evidence'))
      for(const e of data.evidence.slice(0,30))add('p',e.rule+' / '+(e.source==='followup'?(connected?'followup.log':'f2'):(connected?'incident.log':'f1'))+l(' · строка ',' · line ')+e.line)
    }
    if(data.advice&&(!connected||data.review?.rule===data.priority)){add('small',l('Рекомендация · EN','Recommendation'));add('p',data.advice)}
    add('h3',l('Следующий шаг','Next step'))
    add('p',connected&&data.next==='provide_followup_log'
      ?l('Добавьте followup.log в каталог проекта на сервере и повторите проверку.','Place followup.log in the server project directory and recheck.')
      :tips[data.next]||data.next||data.state)
}
