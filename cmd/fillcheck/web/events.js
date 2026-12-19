"use strict";

function createEvents($,num,time,book){
  const box=$("timeline"),body=$("eventBody"),status=$("eventStatus");
  const filters=Array.from($("eventFilters").children);
  const impacts=["advance","fill","cancel","expire"];
  const changes={activate:"Постановка",advance:"Продвижение",fill:"Исполнение",cancel:"Отмена",adjust:"Сверка",expire:"Истечение"};
  const marketNames={submission:"Новая заявка",cancellation:"Частичная отмена",deletion:"Снятие заявки",execution:"Исполнение", "hidden-execution":"Скрытая сделка",cross:"Аукционная сделка",halt:"Режим торгов"};
  const eventCode={submission:1,cancellation:2,deletion:3,execution:4,"hidden-execution":5,cross:6,halt:7};
  const rates=[2,4,8,1,0.5];
  let run,page,active=false,before=false,kind="",pin=0,at=0,generation=0,pending=false,rate=0,timer,playing=false,seekTimer,abort;
  const price=v=>num(v/10000,v%100?4:2)+" $";
  const shares=q=>num(q)+" шт.";
  const side=s=>s==="buy"?"Покупка":"Продажа";
  const timestamp=t=>time(t)+"."+String(t%1e9).padStart(9,"0");
  const step=i=>page?.steps[i-page.start];
  const matches=(s,k,id)=>!k&&!id||s.changes.some(c=>(!id||id===c.id)&&(!k||(k==="impact"?impacts.includes(c.kind):k===c.kind)));
  function offline(data){
    const counts={};
    for(const filter of filters){
      const k=filter.dataset.kind;
      counts[k]=data.reduce((n,s)=>n+Number(matches(s,k,0)),0);
    }
    return {start:0,total:data.length,steps:data,counts};
  }
  function nearby(q){
    if(!page)return;
    const {index,direction=0,order=0,kind:k=""}=q;
    let target=index;
    if(q.time!==undefined){
      if(page.start>0||page.steps.length!==page.total)return;
      target=Math.max(0,page.steps.findLastIndex(s=>s.frame.time<=q.time));
    }else if(direction){
      for(target=index+direction;target>=0&&target<page.total;target+=direction){
        if(!step(target))return;
        if(matches(step(target),k,order))break;
      }
    }
    if(target<0||target>=page.total)return {found:false,index:Math.min(page.total-1,Math.max(0,index))};
    const margin=Math.min(4,target),right=Math.min(4,page.total-1-target);
    if(step(target-margin)&&step(target+right))return {found:true,index:target};
  }
  function pause(){
    clearTimeout(timer);playing=false;
    const b=$("eventPlay");
    b.querySelector("use").setAttribute("href","#i-play");
    b.title="Воспроизвести события";b.setAttribute("aria-label",b.title);
  }
  function leave(){
    const t=active?step(at)?.frame.time:undefined;
    pause();clearTimeout(seekTimer);abort?.abort();generation++;
    active=pending=false;before=false;
    book.leaveEvents();
    box.classList.remove("withEvents","waitingEvents");
    $("eventView").hidden=$("eventHistory").hidden=$("stepOrderNote").hidden=true;
    return t;
  }
  function clear(){
    leave();run=page=null;kind="";pin=at=0;
    $("eventMode").disabled=true;
    $("orderID").value="";
    status.textContent="";
    $("tapeRows").replaceChildren();
  }
  function init(result){
    run=result;
    const unavailable=!!examples&&!result.events?.length;
    $("eventMode").disabled=unavailable;
    $("eventMode").title=unavailable?"Пошаговая история этого теста доступна в локальном приложении":"Открыть биржевые события";
  }
  function notify(message="",error=false){
    status.textContent=message;
    status.classList.toggle("eventError",error);
  }
  function syncControls(){
    const first=!page||at===0,last=!page||at===page.total-1;
    $("eventPrev").disabled=pending||first;
    $("eventNext").disabled=pending||last;
    $("eventSeek").disabled=!page||page.total<2||pending;
    $("eventPlay").disabled=!page||page.total<2;
    $("eventBody").setAttribute("aria-busy",pending);
    for(const b of filters){
      const k=b.dataset.kind;
      b.setAttribute("aria-pressed",k===kind);
      b.disabled=pending||(!page?.counts[k]&&!!k);
      let count=b.querySelector("small");
      if(!count){count=el("small");b.append(count)}
      count.textContent=num(k?page?.counts[k]||0:page?.total||0);
    }
    $("unpin").hidden=!pin;
    $("orderID").value=pin?String(pin):"";
  }
  function marketTitle(s){
    if(s.type==="halt")return s.price===1?"Торги возобновлены":s.price===0?"Только котировки":"Остановка торгов";
    return marketNames[s.type]||"Биржевое сообщение";
  }
  function explainMarket(s){
    $("marketLabel").textContent="Биржа · строка "+num(s.seq+1);
    $("marketType").textContent="LOBSTER "+eventCode[s.type];
    const label=$("marketAction"),onSide=s.type!=="halt"&&s.type!=="cross";
    label.textContent=marketTitle(s);
    if(onSide)label.append(el("small",side(s.side),s.side));
    const facts=[];
    if(s.id&&String(s.id)!=="0")facts.push("ID "+s.id);
    if(s.type!=="halt")facts.push(shares(s.qty)+" × "+price(s.price));
    else facts.push("На этом сообщении наши заявки не исполняются");
    if(s.corrections)facts.push("Коррекций L2 · "+num(s.corrections));
    $("marketFacts").textContent=facts.join("   ·   ");
  }
  function cancelWhy(c){
    const params=run.strategy.params||{};
    if(c.reason==="reprice")
      return "Лучшая цена изменилась с "+price(c.price)+" до "+price(c.replacementPrice)+". Maker снял старую заявку и выставил #"+c.replacementId+" в конце очереди.";
    if(run.strategy.name==="maker"){
      const size=Number(params.size)||100,limit=Number(params.max_position)||500;
      if(c.previousBest===0||!c.previousBest)return "На прошлом шаге исчезла лучшая цена на этой стороне стакана.";
      const position=c.previousPosition??0;
      if(Math.abs(position+(c.side==="buy"?size:-size))>limit)
        return "Maker снял заявку из-за лимита позиции "+shares(limit)+" Позиция перед шагом "+shares(position);
    }
    return "Стратегия отправила команду снятия на предыдущем шаге.";
  }
  function description(c,s){
    const pos=num(c.before)+" → "+num(c.after)+" шт.";
    if(c.kind==="advance"){
      const action={execution:"Исполнено",cancellation:"Отменено",deletion:"Снято"}[c.reason]||"Ушло";
      const first=c.after===0&&s.frame.orders.some(o=>o.id===c.id&&o.visible&&o.ahead===0);
      return [pos,action+" "+shares(c.qty)+" перед нами. "+(first?"Теперь наша заявка первая по этой цене.":"Остаток нашей заявки "+shares(c.remaining))];
    }
    if(c.kind==="cancel")return ["Снято "+shares(c.qty),cancelWhy(c)];
    if(c.kind==="activate"){
      const fact=c.reason==="market"?"Рыночная заявка без ожидания в очереди.":c.unknown?"Цена вне известной глубины.":"При постановке впереди "+shares(c.before);
      return [side(c.side)+" "+shares(c.qty)+(c.price?" × "+price(c.price):""),fact];
    }
    if(c.kind==="fill"){
      const why={fifo:"В истории исполнили заявку за нами. По FIFO этот объём сначала получила бы наша заявка.",
        through:"Сделка прошла сквозь нашу цену. По правилам L3 наш уровень исполнен раньше.",
        cross:"Встречная заявка пересекла нашу лимитную цену.",
        aggressive:"Наша заявка забрала встречный объём из стакана при активации."};
      return [shares(c.qty)+" × "+price(c.price),(why[c.reason]||"Исполнение по модели L3.")+(c.remaining?" Осталось "+shares(c.remaining):" Заявка закрыта.")];
    }
    if(c.kind==="expire")return ["Остаток "+shares(c.qty),s.frame.halted?"Торги остановлены. Остаток рыночной заявки снят.":"Неисполненный остаток рыночной заявки истёк. В очередь он не попадает."];
    if(c.reason==="hidden")return ["За глубиной","Цена вышла за видимые уровни. Объём впереди неизвестен."];
    if(c.reason==="visible")return ["Снова в стакане","Уровень снова виден. Впереди "+shares(c.after)];
    return [pos,"Объём впереди уточнён при сверке с биржевым снимком L2."];
  }
  function noImpact(s){
    if(s.frame.halted||s.type==="cross"||s.type==="halt")return "На этом шаге сопоставление заявок приостановлено.";
    if(!s.frame.orders.length)return "На этом шаге у стратегии нет открытых лимитных заявок.";
    const same=s.frame.orders.find(o=>o.side===s.side&&o.price===s.price);
    if(!same)return "Событие на другом уровне не изменило приоритет наших заявок.";
    if(s.type==="hidden-execution")return "Скрытая сделка по нашей цене не меняет видимую очередь L3.";
    if(s.type==="submission")return "Новая заявка встала за нашей заявкой #"+same.id+". Объём впереди не изменился.";
    const old=step(at-1)?.frame.orders.find(o=>o.id===same.id);
    if(old&&old.behind>same.behind)return "Объём уменьшился позади заявки #"+same.id+". Наш приоритет не изменился.";
    return "Объём впереди и остаток нашей заявки не изменились.";
  }
  function explainOrders(s){
    const panel=$("verdict"),cause=$("jumpCause");
    panel.replaceChildren();
    const commands=s.changes.some(c=>["activate","cancel"].includes(c.kind));
    cause.hidden=!commands||at===0;
    if(!cause.hidden)cause.textContent="Решение на шаге "+num(at)+" ↗";
    if(!s.changes.length){
      panel.append(el("h3","Без изменений для нас"),el("p",noImpact(s)));
      return;
    }
    const ids=new Set(s.changes.filter(c=>c.kind==="cancel"&&c.replacementId).map(c=>c.replacementId));
    const rows=s.changes.filter(c=>c.kind!=="activate"||c.id===pin||(!ids.has(c.id)&&!s.changes.some(t=>t.id===c.id&&(t.kind==="fill"||t.kind==="expire"))));
    for(const c of rows){
      const row=el("div",undefined,"effectRow "+c.kind);
      const badge=el("button",(c.kind==="fill"&&c.remaining?"Частичное исполнение":changes[c.kind])+" #"+c.id,"changeTag");
      badge.title="События заявки #"+c.id;
      badge.onclick=()=>filter("",c.id);
      const [headline,details]=description(c,s);
      const title=el("h3");
      title.append(badge,el("span",headline));row.append(title,el("p",details));
      panel.append(row);
    }
  }
  function showDecision(){
    const cancel=step(at+1)?.changes.filter(c=>c.kind==="cancel");
    if(!cancel?.length)return;
    const note=cancel.map(c=>c.replacementId?"#"+c.id+" → #"+c.replacementId+" по "+price(c.replacementPrice):"снять #"+c.id);
    const btn=el("button","Решение стратегии · "+note.join(", ")+"   ·   Применено на шаге "+num(at+2)+" ↗","pendingChange");
    btn.onclick=()=>jump(at+1);
    const panel=$("verdict");
    if(!step(at).changes.length){
      panel.replaceChildren(el("h3",cancel.some(c=>c.replacementId)?"Maker переносит заявку на лучшую цену":"Стратегия снимает заявку"));
      panel.append(el("p","На этом шаге заявка ещё в стакане. Команда вступит в силу перед следующим событием."));
    }
    panel.append(btn);
  }
  function renderTape(){
    const first=Math.max(0,Math.min(at-2,page.total-5)),items=[];
    for(let i=first;i<Math.min(first+5,page.total);i++){
      const s=step(i);
      if(!s)continue;
      const row=el("button",undefined,"tapeRow");
      row.setAttribute("aria-current",String(at===i));
      row.onclick=()=>jump(i);
      const c=s.changes.find(c=>impacts.includes(c.kind))||s.changes[0];
      const desc=s.type==="halt"?"—":num(s.qty)+" × "+price(s.price);
      row.append(el("span","№ "+num(i+1)),el("time",timestamp(s.frame.time)),el("b",marketTitle(s)),
        el("span",s.type==="halt"?"—":side(s.side),s.side),el("span",desc),el("span",s.id==="0"?"—":"ID "+s.id),
        el("span",c?changes[c.kind]+" #"+c.id:"—",c?"tapeImpact "+c.kind:""));
      items.push(row);
    }
    $("tapeRows").replaceChildren(...items);
  }
  function compare(useBefore){
    const s=step(at);
    before=useBefore&&!!step(at-1);
    const view=before?step(at-1):s;
    const frame=view.frame;
    const [a,b]=$("compareStep").children;
    a.disabled=!step(at-1);
    a.setAttribute("aria-pressed",before);b.setAttribute("aria-pressed",!before);
    $("eventPnl").textContent=num(view.pnl/10000,4,true)+" $";
    $("eventPnl").className=view.pnl>0?"positive":view.pnl<0?"negative":"";
    $("eventPos").textContent=shares(frame.position);
    $("eventFills").textContent=num(frame.fills);
    book.drawEvent(s,view,pin,timestamp(frame.time)+" · "+(before?"До шага ":"После шага ")+num(at+1));
  }
  function show(){
    const s=step(at);
    if(!s||!Array.isArray(s.changes))throw Error("Некорректный ответ для выбранного события.");
    const seek=$("eventSeek");
    $("eventIndex").value=String(at+1);
    $("eventTotal").textContent="из "+num(page.total);
    $("eventTime").textContent=timestamp(s.frame.time);
    seek.max=String(page.total-1);seek.value=String(at);
    seek.setAttribute("aria-valuetext","Событие "+num(at+1));
    seek.style.setProperty("--progress",100*at/(page.total-1||1)+"%");
    explainMarket(s);explainOrders(s);showDecision();compare(false);renderTape();
    box.classList.remove("waitingEvents");
    body.hidden=$("eventHistory").hidden=false;
  }
  async function fetchPage(q){
    const hit=nearby(q);
    if(hit)return hit;
    if(examples)throw Error("Этот шаг не входит в автономный отчёт.");
    abort=new AbortController();
    const res=await request("events/"+run.id,q,abort.signal);
    if(!Number.isSafeInteger(res.total)||!res.total||!res.steps?.length)throw Error("Нет биржевых событий за этот период.");
    return res;
  }
  async function seek(q,options={}){
    if(!active||pending)return false;
    const g=generation;
    pending=true;
    const waiting=setTimeout(()=>{
      if(active&&generation===g){
        notify("Восстанавливаем очередь L3 из архива и сверяем результат…");
        syncControls();
      }
    },180);
    notify();
    try{
      let reply=await fetchPage(q);
      if(!active||generation!==g)return false;
      if(reply.steps&&(reply.found||body.hidden))page=reply;
      if(!reply.found&&options.example&&page.counts.fill){
        reply=await fetchPage({index:-1,direction:1,kind:"fill"});
        if(!active||generation!==g)return false;
        if(reply.steps)page=reply;
      }
      if(!reply.found&&!options.example&&!body.hidden){
        pause();
        notify(options.filter?"Подходящих событий нет. Проверьте номер заявки и фильтр.":q.direction===-1?"Раньше подходящих событий нет.":"Дальше подходящих событий нет.");
        return false;
      }
      if(!reply.found&&!options.example)notify("Подходящих событий нет. Показано начало теста.");
      else notify();
      if(options.filter&&reply.found){
        kind=q.kind||"";pin=q.order||0;
      }else if(!reply.found||options.reset){kind="";pin=0}
      at=reply.index;
      show();
      return true;
    }catch(error){
      if(g===generation&&active){
        pause();notify("Не удалось открыть событие. "+error.message,true);
      }
      return false;
    }finally{
      clearTimeout(waiting);
      if(g===generation){
        pending=false;abort=null;
        syncControls();
      }
    }
  }
  async function open(query){
    if(!run)return;
    if(active){
      if(query?.order)return filter("",query.order);
      if(!body.hidden||pending)return;
    }
    active=true;before=false;
    box.classList.add("withEvents","waitingEvents");
    $("eventView").hidden=$("stepOrderNote").hidden=false;
    body.hidden=$("eventHistory").hidden=true;
    if(!page&&run.events)page=offline(run.events);
    if(query?.order)return filter("",query.order);
    if(query)return seek(query,{reset:true});
    return seek({index:-1,kind:"advance",direction:1},{example:true,reset:true});
  }
  function jump(index){
    pause();clearTimeout(seekTimer);
    if(!Number.isInteger(index)||index<0||index>=page.total){
      $("eventIndex").value=String(at+1);notify("Введите номер от 1 до "+num(page.total)+".");return;
    }
    return seek({index},{reset:true});
  }
  function filter(k,id){
    pause();clearTimeout(seekTimer);
    if(!k&&!id)return jump(at);
    return seek({index:-1,direction:1,kind:k,order:id},{filter:true});
  }
  function move(direction){
    if(!active||!page||pending)return;
    return seek({index:at,direction,kind,order:pin});
  }
  function play(){
    if(playing){pause();return}
    if(!page||pending)return;
    playing=true;
    const b=$("eventPlay");
    b.querySelector("use").setAttribute("href","#i-pause");
    b.title="Пауза";b.setAttribute("aria-label",b.title);
    const g=generation;
    async function tick(restart){
      if(!playing||generation!==g)return;
      const moved=restart?await seek({index:-1,direction:1,kind,order:pin}):await move(1);
      if(!playing||generation!==g)return;
      if(!moved||at===page.total-1){pause();return}
      timer=setTimeout(()=>tick(false),1000/rates[rate]);
    }
    tick(at===page.total-1);
  }
  function stepOne(dir){
    pause();clearTimeout(seekTimer);return move(dir);
  }
  $("eventPlay").onclick=play;
  $("eventPrev").onclick=()=>stepOne(-1);
  $("eventNext").onclick=()=>stepOne(1);
  $("eventSpeed").onclick=()=>{
    rate=(rate+1)%rates.length;
    $("eventSpeed").textContent=String(rates[rate]).replace(".",",")+"/с";
  };
  $("jumpCause").onclick=()=>jump(at-1);
  $("eventIndex").onchange=e=>jump(Number(e.target.value)-1);
  $("eventIndex").onfocus=e=>{pause();e.target.select()};
  $("eventIndex").onkeydown=e=>{if(e.key==="Enter")e.target.blur()};
  $("eventSeek").oninput=e=>{
    pause();clearTimeout(seekTimer);
    const index=Number(e.target.value);
    $("eventIndex").value=String(index+1);
    e.target.style.setProperty("--progress",100*index/(page.total-1||1)+"%");
    seekTimer=setTimeout(()=>jump(index),65);
  };
  $("eventSeek").onchange=e=>jump(Number(e.target.value));
  for(const btn of filters)btn.onclick=()=>filter(btn.dataset.kind,pin);
  for(const btn of $("compareStep").children)btn.onclick=()=>{pause();compare(btn.dataset.state==="before")};
  $("orderID").onfocus=e=>{pause();e.target.select()};
  $("unpin").onclick=()=>jump(at);
  $("orderSearch").onsubmit=e=>{
    e.preventDefault();
    const val=$("orderID").value.trim();
    if(!val)return jump(at);
    if(!/^\d+$/.test(val)||Number(val)<1){notify("Введите положительный номер заявки.");return}
    $("orderID").blur();
    filter("",Number(val));
  };
  document.addEventListener("keydown",e=>{
    if(!active||!page||pending||$("modal").open||e.altKey||e.ctrlKey||e.metaKey||e.target.matches("input,textarea,select"))return;
    if(e.key==="ArrowLeft"||e.key==="ArrowRight"){
      e.preventDefault();stepOne(e.key==="ArrowLeft"?-1:1);
    }else if(e.key===" "&&!e.target.closest("button,a")){
      e.preventDefault();play();
    }
  });
  return {clear,init,open,leave,pause};
}
