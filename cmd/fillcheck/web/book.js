"use strict";

function createBook($,num,time,follow,inspect) {
  let frames,index=-1,depth=5,candidate,tracked,algo,eventFrame=null;
  const price=v=>num(v/10000,v%100===0?2:4);
  const side=s=>s==="buy"?"Покупка":"Продажа";
  const shares=q=>num(q)+" шт.";
  const text=(node,value)=>{if(node.textContent!==value)node.textContent=value};
  const cards=$("orderCards");
  const valid=Number.isSafeInteger;
  const positive=v=>valid(v)&&v>0;
  const nonnegative=v=>valid(v)&&v>=0;
  const anonymous=id=>id==="0"||id===0;
  const orderID=id=>nonnegative(id)||(typeof id==="string"&&/^\d{1,19}$/.test(id));
  const trade=o=>o&&positive(o.id)&&positive(o.price)&&positive(o.qty)&&["buy","sell"].includes(o.side);
  function validQueue(o){
    if(!trade(o)||typeof o.visible!=="boolean"||![o.ahead,o.behind,o.anonymous].every(nonnegative))return false;
    if(o.aggregated)return !o.entries&&o.visible&&o.anonymous<=o.ahead;
    let ahead=0,behind=0,unknown=0;
    for(const entry of o.entries||[]){
      if(!orderID(entry.id)||!positive(entry.qty)||typeof entry.behind!=="boolean")return false;
      if(entry.behind)behind+=entry.qty;
      else ahead+=entry.qty;
      if(anonymous(entry.id))unknown+=entry.qty;
    }
    return ahead===o.ahead&&behind===o.behind&&unknown===o.anonymous;
  }
  function validFrame(frame,t){
    const levels=rows=>Array.isArray(rows)&&rows.length<=10&&rows.every(l=>positive(l.price)&&positive(l.qty));
    return frame?.time===t&&levels(frame.bids)&&levels(frame.asks)&&Array.isArray(frame.orders)&&
      frame.orders.every(validQueue)&&valid(frame.position)&&nonnegative(frame.fills)&&
      (frame.fills?trade(frame.lastFill)&&valid(frame.lastFill.time)&&frame.lastFill.time<=t:!frame.lastFill);
  }
  function bestExample(){
    let best=null,previous=new Map();
    frames.forEach((frame,i)=>{
      const next=new Map();
      for(const o of frame.orders){
        if(!o.visible)continue;
        const row=previous.get(o.id)||{id:o.id,first:i,score:0,order:o};
        const before=row.order;
        if(o.ahead<before.ahead)row.score+=4;
        if(o.qty<before.qty)row.score+=6;
        if(o.behind!==before.behind)row.score++;
        if(o.ahead===0&&before.ahead)row.score+=3;
        row.order=o;row.last=i;
        next.set(o.id,row);
        if(row.score>0&&(!best||row.score>best.score))best=row;
      }
      previous=next;
    });
    return best;
  }
  function clear(message="Загружаем стакан…"){
    frames=candidate=tracked=eventFrame=null;index=-1;
    $("bookBody").hidden=true;$("bookMessage").hidden=false;
    $("bookMessage").textContent=message;
    for(const id of ["bookPnl","bookFills","bookPosition"])$(id).textContent="—";
    cards.replaceChildren();
  }
  function load(data,times,strategy,metrics){
    if(!data)throw Error("В этом отчёте нет снимков стакана.");
    if(!Array.isArray(data)||data.length!==times.length||!data.every((f,i)=>validFrame(f,times[i]))||
       data.at(-1).position!==metrics.final_position||data.at(-1).fills!==metrics.trades)
      throw Error("Проверьте book.json и совпадение с результатами L3.");
    frames=data;algo=strategy;index=-1;
    candidate=bestExample();
    track(null);
    $("bookMessage").hidden=true;$("bookBody").hidden=false;
    $("noOrders").textContent=algo==="taker"?"Taker отправляет рыночные заявки. Они сразу забирают доступный объём или истекают и в очереди не стоят.":"На этом срезе нет активных лимитных заявок.";
    $("bookHint").textContent=algo==="taker"?"Рыночные заявки не стоят в очереди.":"Нажмите на заявку, чтобы увидеть очередь по ID.";
    $("depth").hidden=!data.some(f=>f.bids.length>5||f.asks.length>5);
  }
  function ladder(id,type){
    const list=$(id);
    const rows=Array.from({length:10},()=>{
      const row=el("div",undefined,"level"),bar=el("i"),amount=el("span"),own=el("b"),value=el("strong");
      row.append(bar,amount,own,value);list.append(row);
      return {row,bar,amount,own,value};
    });
    return (levels,orders,max,n)=>{
      let sum=0;
      rows.forEach(({row,bar,amount,own,value},i)=>{
        row.hidden=i>=n;
        if(row.hidden)return;
        const level=levels[i];
        row.classList.toggle("changedLevel",!!level&&type===eventFrame?.step.side&&level.price===eventFrame.step.price);
        const mine=level?orders.reduce((total,o)=>total+(o.side===type&&o.price===level.price?o.qty:0),0):0;
        sum+=level?.qty||0;
        text(amount,level?num(level.qty):"—");
        text(value,level?price(level.price):"—");
        own.hidden=!mine;
        if(mine){text(own,"Мы · "+num(mine));own.title="Наш остаток на уровне — "+shares(mine)}
        bar.style.width=(level?100*level.qty/max:0)+"%";
      });
      return sum;
    };
  }
  const bids=ladder("bids","buy"),asks=ladder("asks","sell");
  function market(f){
    const n=Math.min(depth,Math.max(1,f.bids.length,f.asks.length));
    const max=Math.max(1,...f.bids.slice(0,n).map(l=>l.qty),...f.asks.slice(0,n).map(l=>l.qty));
    const buy=bids(f.bids,f.orders,max,n),sell=asks(f.asks,f.orders,max,n);
    const ratio=buy+sell?Math.round(100*buy/(buy+sell)):null;
    text($("bidWeight"),ratio===null?"—":ratio+"%");
    text($("askWeight"),ratio===null?"—":(100-ratio)+"%");
    $("weightBar").style.width=(ratio??0)+"%";
    $("weightBar").parentNode.classList.toggle("empty",ratio===null);
    text($("depthNote"),"Объём в акциях · наши заявки учтены отдельно");
    $("halted").hidden=!f.halted;
    const spread=f.bids.length&&f.asks.length?price(f.asks[0].price-f.bids[0].price)+" $":"—";
    text($("spread"),"Спред "+spread);
  }
  function makeCard(){
    const node=el("button",undefined,"orderCard");
    const top=el("span",undefined,"orderTop"),direction=el("b"),id=el("span"),priority=el("small"),quote=el("strong");
    top.append(direction,id,priority,quote,el("i"));
    const ribbon=el("span",undefined,"ribbon"),labels=el("span",undefined,"orderLabels");
    for(const label of ["Впереди","Наша","Позади"]){
      const item=el("span",label);
      item.append(el("b"));labels.append(item);
    }
    const note=el("span",undefined,"orderNote");
    node.append(top,ribbon,labels,note);
    node.onclick=()=>showOrder(node.order);
    node.update=o=>{
      node.order=o;node.dataset.side=o.side;
      node.classList.toggle("tracked",eventFrame?eventFrame.step.changes.some(c=>c.id===o.id):o.id===tracked?.id);
      node.classList.toggle("pinned",o.id===eventFrame?.pin);
      text(direction,side(o.side));text(id,"#"+o.id);text(quote,price(o.price)+" $");
      priority.hidden=!o.visible;
      text(priority,o.anonymous?"Оценка L3":o.aggregated?"Суммарно":"Место "+(1+(o.entries||[]).filter(e=>!e.behind).length));
      priority.title=o.anonymous?"Анонимный объём учтён впереди. Порядковый номер неизвестен.":"Восстановленная очередь по этой цене";
      const values=[o.ahead,o.qty,o.behind];
      values.forEach((q,i)=>text(labels.children[i].lastChild,o.visible||i===1?num(q):"—"));
      ribbon.hidden=!o.visible;
      note.hidden=o.visible;
      if(o.visible)segments(ribbon,o);
      else text(note,"Цена вне доступной глубины. Очередь неизвестна.");
    };
    return node;
  }
  function segments(ribbon,order){
    const entries=order.entries||[];
    const parts=order.aggregated||entries.length>36?
      [[order.ahead,"ahead"],[order.qty,"mine"],[order.behind,"behind"]].filter(p=>p[0]):
      [...entries.filter(e=>!e.behind).map(e=>[e.qty,anonymous(e.id)?"anon":"ahead"]),
       [order.qty,"mine"],...entries.filter(e=>e.behind).map(e=>[e.qty,"behind"])];
    while(ribbon.childElementCount>parts.length)ribbon.lastChild.remove();
    parts.forEach(([qty,kind],i)=>{
      if(!ribbon.children[i])ribbon.append(el("i"));
      const item=ribbon.children[i];
      item.className=kind;item.style.flexGrow=qty;
    });
  }
  function orders(f){
    const active=f.orders.slice().sort((a,b)=>a.side.localeCompare(b.side));
    while(cards.childElementCount>active.length)cards.lastChild.remove();
    active.forEach((o,i)=>{
      if(!cards.children[i])cards.append(makeCard());
      cards.children[i].update(o);
    });
    $("noOrders").hidden=!!f.orders.length;
    const t=f.lastFill;
    text($("lastFill"),t?time(t.time,true).slice(0,12)+" · "+side(t.side).toLowerCase()+" "+num(t.qty)+" × "+price(t.price)+" $":"Пока нет");
  }
  function draw(i,pnl,stamp){
    eventFrame=null;
    text($("bookPnl"),num(pnl,2,true)+" $");
    $("bookPnl").className=pnl<0?"negative":pnl>0?"positive":"";
    if(!frames||i===index)return;
    const frame=frames[i];index=i;
    text($("bookPosition"),num(frame.position,0,true));
    text($("bookFills"),num(frame.fills));
    text($("bookStamp"),stamp+"   ·   Срез "+num(i+1)+" из "+num(frames.length));
    market(frame);orders(frame);
  }
  function drawEvent(step,snapshot,pin,stamp){
    const frame=snapshot.frame;
    if(!validFrame(frame,frame.time))throw Error("Некорректный снимок события.");
    eventFrame={step,frame,pin};index=-1;
    text($("bookStamp"),stamp);
    text($("stepOrderNote"),snapshot===step?"После события":"До события");
    market(frame);orders(frame);
  }
  function leaveEvents(){
    eventFrame=null;index=-1;
  }
  function showOrder(order){
    if(!order||!eventFrame&&index<0)return;
    const snapshot=eventFrame?.frame||frames[index],at=index;
    openDialog(side(order.side)+" #"+order.id);
    const detail=$("detail");
    detail.append(el("p",time(snapshot.time,true)+" · "+price(order.price)+" $ · остаток "+shares(order.qty)));
    if(!$("eventMode").disabled){
      const events=el("button","По событиям · заявка #"+order.id,"outline stepOrder");
      events.onclick=()=>{$("modal").close();inspect(order.id)};
      detail.append(events);
    }
    if(!order.visible){
      detail.append(el("p","Цена за пределами видимой глубины рынка. Положение заявки неизвестно."));
      return;
    }
    const entries=order.entries||[];
    const rows=entries.filter(e=>!e.behind).map(e=>[anonymous(e.id)?"Впереди · анонимный объём":"Впереди · #"+e.id,shares(e.qty)]);
    if(order.aggregated)rows.push(["Всего впереди",shares(order.ahead)]);
    const ourIndex=rows.length;
    rows.push(["Наша заявка · #"+order.id,shares(order.qty)]);
    for(const e of entries)if(e.behind)rows.push(["Позади · #"+e.id,shares(e.qty)]);
    if(order.aggregated)rows.push(["Всего позади",shares(order.behind)]);
    const list=el("section",undefined,"queueDetail");
    for(const [i,[name,quantity]] of rows.entries()){
      const row=el("div",undefined,i===ourIndex?"ourEntry":"");
      row.append(el("span",name),el("b",quantity));list.append(row);
    }
    detail.append(list);
    if(order.aggregated)detail.append(el("p","На уровне больше 256 записей. Сохранены суммарные объёмы очереди."));
    if(order.anonymous)detail.append(el("p","Анонимный объём — "+shares(order.anonymous)+". Модель относит его к началу очереди. Точное место заявки неизвестно."));
    else if(!order.aggregated)detail.append(el("p","Место в восстановленной очереди по этой цене — "+(ourIndex+1)+". Приоритет у заявок, которые пришли раньше."));
    if(eventFrame)return;
    const has=i=>frames[i]?.orders.some(o=>o.id===order.id&&o.visible);
    let first=at,last=at;
    while(has(first-1))first--;
    while(has(last+1))last++;
    if(last>first){
      const btn=el("button","Проследить заявку #"+order.id,"primary followThis");
      btn.onclick=()=>{$("modal").close();follow({id:order.id,first,last})};
      detail.append(btn);
    }
  }
  for(const btn of $("depth").children)btn.onclick=()=>{
    depth=Number(btn.dataset.count);
    for(const b of $("depth").children)b.setAttribute("aria-pressed",b===btn);
    if(eventFrame)market(eventFrame.frame);
    else if(index>=0)market(frames[index]);
  };
  function track(order){
    tracked=order;
    if(order)order.values=frames.slice(order.first,order.last+1).map(f=>f.orders.find(o=>o.id===order.id).ahead);
    if(index>=0)orders(frames[index]);
    $("follow").lastChild.textContent=tracked?"Заявка #"+tracked.id+" · повтор":"Проследить заявку";
    $("follow").hidden=!tracked&&!candidate;
  }
  $("follow").onclick=()=>{
    if(tracked||candidate)follow(tracked||candidate);
  };
  return {draw,drawEvent,leaveEvents,clear,load,track,untrack:()=>track(null),data:()=>frames||undefined,
    tracked:()=>tracked,volume:i=>tracked.values[i-tracked.first]};
}
