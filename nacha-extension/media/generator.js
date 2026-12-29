(()=>{
  const vscode=acquireVsCodeApi();
  const main=document.querySelector('main');
  const {transactions,fileHeader,...codes}=JSON.parse(decodeURIComponent(main.dataset.reasons));
  const defaultReason=kind=>Object.keys(codes[kind]||{})[0]||'';
  function localDate(){
    const now=new Date();
    return new Date(+now-now.getTimezoneOffset()*60000).toISOString().slice(0,10);
  }
  const entry=kind=>({repeat:1,code:defaultReason(kind),transactionCodes:{},account:'41420185647',
    individualId:'',name:'',rdfi:'03117611',amount:'',memo:''});
  const batch=()=>({repeat:1,kind:'payment',secs:['PPD'],company:'Wells Fargo',companyId:'121042882',
    description:'',odfi:'35506071',effective:'',settlementDate:localDate(),entries:[entry('payment')]});
  const defaults=()=>({useGeneratorHeader:true,batches:[batch()]});
  const plan=defaults();
  const fmt=n=>n.toLocaleString('en-US');
  const count=(n,label)=>fmt(n)+' '+label+(n===1?'':label==='batch'?'es':'s');
  const copies=b=>b.entries.reduce((sum,e)=>sum+e.repeat,0);
  const summaries=new Map();
  const expanded=new WeakSet();
  function el(tag,cls,...content){
    const node=document.createElement(tag);
    node.className=cls;
    node.append(...content);
    return node;
  }
  function button(text,cls,action,title=text){
    const node=el('button',cls,text);
    node.type='button';
    node.title=title;
    node.setAttribute('aria-label',title);
    node.onclick=action;
    return node;
  }
  function field(obj,key,label,hint='',attrs={}){
    const input=el('input','');
    input.type=attrs.type||'text';
    Object.assign(input,attrs);
    input.name=key;
    input.placeholder=hint;
    input.value=obj[key];
    input.oninput=()=>{
      obj[key]=key==='repeat'?Number(input.value):input.value;
      error.textContent='';
      update();
    };
    return el('label',key,el('span','caption',label),input);
  }
  function routing(obj,key,label){
    return field(obj,key,label,'8 or 9 digits',{inputMode:'numeric',pattern:'[0-9]{8,9}',maxLength:9,required:true,
      title:'Enter eight digits or a full nine-digit routing number.'});
  }
  function repeat(obj,label,max){
    const box=field(obj,'repeat',label,'',{type:'number',min:'1',max:String(max),step:'1',required:true});
    box.append(el('b','times','×'));
    return box;
  }
  function pick(obj,key,label,options,change){
    const select=el('select','');
    select.name=key;
    for(const [value,text] of Object.entries(options))select.add(new Option(text,value));
    select.value=obj[key];
    select.onchange=()=>{obj[key]=select.value;change?.();error.textContent='';};
    return el('label',key,el('span','caption',label),select);
  }
  function more(obj,label,...fields){
    const details=el('details','more',el('summary','',label),el('div','grid',...fields));
    details.open=expanded.has(obj);
    details.ontoggle=()=>{if(details.isConnected)details.open?expanded.add(obj):expanded.delete(obj);};
    return details;
  }
  function remove(list,i,label){
    const btn=button('×','remove',()=>{list.splice(i,1);render();},'Remove '+label);
    btn.disabled=list.length===1;
    return btn;
  }
  const families={
    '05':['PPD','CCD','CTX','WEB','CIE','ACK','ATX','DNE','ENR','TRX'],
    '02':['POS','MTE','SHR'],none:['ARC','BOC','POP','RCK','TEL','TRC','XCK'],
    intl:['IAT'],'98':['COR'],advice:['ADV']
  };
  families['99']=[...families['05'],...families['02'],...families.none,'IAT'].filter(c=>c!=='ACK');
  const choices={payment:['05','02','none','intl'],reversal:['05','02','none','intl'],return:['99'],noc:['98'],adv:['advice']};
  const forward=b=>b.kind==='payment'||b.kind==='reversal';
  const available=(b,type)=>b.kind==='reversal'?families[type].filter(c=>c!=='ENR'):families[type];
  const compatible=b=>choices[b.kind].flatMap(t=>available(b,t));
  const labels={'05':'05 · Payment','02':'02 · Terminal','99':'99 · Return','98':'98 · NOC',
    none:'None',intl:'10–16 · IAT',advice:'None · ADV'};
  const idSupported=sec=>!['ADV','ACK','ATX','ARC','BOC','POP','RCK','TRC','XCK','SHR'].includes(sec);
  const editableMemo=b=>forward(b) && b.secs.some(c=>families['05'].includes(c)&&!['DNE','ENR'].includes(c));
  const details=b=>active(b).map(type=>labels[type].split(' · ')[0]).join(' / ');
  const has=(b,type)=>b.secs.some(code=>families[type].includes(code)) && choices[b.kind].includes(type);
  const active=b=>choices[b.kind].filter(type=>has(b,type));
  function setCodes(b,secs){

    b.secs=secs;
    b.repeat=Math.max(b.repeat,secs.length,1);
    render();
  }
  function tags(b){
    const addenda=el('div','tags');
    const sec=el('div','tags');
    for(const type of choices[b.kind]){
      const enabled=has(b,type);
      const family=available(b,type);
      const tag=button(labels[type],'chip',()=>{
        setCodes(b,enabled?b.secs.filter(c=>!family.includes(c)):[...b.secs,family[0]]);
      },'Addenda '+type);
      tag.setAttribute('aria-pressed',String(enabled));
      addenda.append(tag);

      const group=el('div','family');
      if(choices[b.kind].length>1)group.append(el('small','familyLabel',labels[type].split(' · ')[0]));
      for(const code of family){
        const on=b.secs.includes(code);
        const chip=button(code,'chip',()=>setCodes(b,on?b.secs.filter(c=>c!==code):[...b.secs,code]));
        chip.title=code+' · '+labels[type];
        chip.setAttribute('aria-pressed',String(on));
        group.append(chip);
      }
      sec.append(group);
    }
    const all=compatible(b);
    const selectAll=button('Select all','link',()=>setCodes(b,all),'Select all compatible SEC codes');
    const selectNone=button('Select None','link clearSec',()=>setCodes(b,[]));
    selectNone.disabled=!b.secs.length;
    const note=el('div','caption rules');
    if(b.kind!=='reversal' && b.secs.length>1){
      if(b.secs.includes('ENR'))note.append('ENR uses AUTOENROLL. ');
      if(b.secs.includes('RCK'))note.append('RCK uses REDEPCHECK. ');
    }
    if(b.secs.some(c=>['TRC','XCK','SHR'].includes(c)))note.append('TRC, XCK and SHR use generated check or card data in the name field. ');
    if(b.secs.includes('IAT'))note.append('IAT batches follow domestic batches and include Addenda 10–16. ');
    if(b.kind==='adv')note.append('Accounting advice uses its own file and supports 9,999 entries.');
    return el('div','selection',
      el('div','addenda',el('span','caption','Addenda'),addenda),
      el('div','sec',el('div','secHeading',el('span','caption','SEC codes'),...(all.length>1?[selectAll]:[]),selectNone),sec),note);
  }
  // Only share a picker between SEC codes with identical choices. Retain an
  // existing selection while it remains compatible with the user's template.
  function groupsFor(b,e){
    const catalog=transactions[b.kind==='adv'?'payment':b.kind];
    const groups=new Map();
    const previous=e.transactionCodes;
    e.transactionCodes={};
    for(const sec of b.secs){
      const options=catalog[sec];
      const key=options.map(o=>o.code).join(',');
      const previousCode=previous[sec];
      let group=groups.get(key);
      if(!group){
        const selected=options.find(o=>o.code===previousCode) || options[0];
        group={options,selected,secs:[],rules:[]};
        groups.set(key,group);
      }
      group.rules.push(options.find(o=>o.code===group.selected.code));
      group.secs.push(sec);
      e.transactionCodes[sec]=group.selected.code;
    }
    return [...groups.values()];
  }
  function transaction(b,e,i){
    const response=b.kind==='return'||b.kind==='noc';
    const groups=groupsFor(b,e);
    const byCode=groups.map(({options,selected,secs})=>{
      const caption=groups.length===1?'Transaction code':secs.join(', ');
      const labels=Object.fromEntries(options.map(o=>[o.code,o.code+' · '+o.label]));
      const model={transaction:String(selected.code)};
      const control=pick(model,'transaction',caption,labels,()=>{
        for(const sec of secs)e.transactionCodes[sec]=Number(model.transaction);
        render();
      });
      control.className='txnPicker'+(response?'':' code');
      const select=control.querySelector('select');
      select.setAttribute('aria-label','Transaction code for '+secs.join(', '));
      select.title=selected.code+' · '+selected.label;
      return control;
    });
    const reason=el('div','reasonText');
    let direction;
    if(response){
      const options=Object.fromEntries(Object.entries(codes[b.kind]).map(([code,title])=>[code,code+' · '+title]));
      direction=pick(e,'code',b.kind==='noc'?'Change code':'Return code',options);
      const select=direction.querySelector('select');
      const explain=()=>{reason.textContent=codes[b.kind][select.value];};
      select.addEventListener('change',explain);
      explain();
    }else if(groups.length===1){
      direction=byCode[0];
    }else{
      direction=el('label','',el('span','caption','Transaction code'),
        el('span','fixed',groups.length?'By SEC · see below':'Select an SEC code'));
    }
    const variable=groups.flatMap(g=>g.rules).filter(rule=>rule.max>0);
    const zeroSecs=groups.flatMap(g=>g.secs.filter((_,i)=>!g.rules[i].max));
    const min=Math.max(0,...variable.map(rule=>rule.min));
    const max=Math.min(9999999999,...variable.map(rule=>rule.max));
    const amount=groups.length&&!variable.length?
      el('label','amount',el('span','caption','Amount ($)'),el('span','fixed','0.00')):
      field(e,'amount','Amount ($)','≤ 5.00',{type:'number',min:String(min/100),max:String(max/100),step:'0.01'});
    const fields=el('div','grid entryFields',direction,amount,
      field(e,'account','DFI account number','Random',{maxLength:b.kind==='adv'?15:17}),remove(b.entries,i,'transaction '+(i+1)));
    const selectors=el('div','txnGroups');
    if(groups.length>1)selectors.append(el('div','caption','Transaction codes by SEC'));
    if(response||groups.length>1)selectors.append(el('div','grid',...byCode));
    if(zeroSecs.length)selectors.append(el('div','caption',zeroSecs.join(', ')+' entries use $0.00.'));
    if(variable.length && max<9999999999)selectors.append(el('div','caption','Maximum amount $'+fmt(max/100)+'.'));
    const extra=[routing(e,'rdfi','RDFI')];
    if(!b.secs.length||b.secs.some(idSupported))extra.push(field(e,'individualId','Individual ID','Random per entry',
      {maxLength:b.secs.length && b.secs.every(c=>['CIE','MTE'].includes(c))?22:15}));
    if(!b.secs.length || b.secs.some(c=>!['SHR','TRC','XCK'].includes(c)))extra.push(field(e,'name',b.secs.some(c=>['CCD','CTX','ATX','ACK','TRX'].includes(c))?'Individual / company name':'Individual name','Random per entry',
      {maxLength:b.secs.some(c=>['CIE','MTE'].includes(c))?15:b.secs.some(c=>['ATX','CTX','TRX'].includes(c))?16:22}));
    const body=el('div','entryBody',fields,reason,selectors,el('div','grid identity',...extra));
    if(editableMemo(b))body.append(field(e,'memo','Payment related information · 05','Random per entry',{maxLength:80}));
    const special=[];
    if(has(b,'02'))special.push('terminal details (02)');
    if(has(b,'05') && b.secs.some(c=>['DNE','ENR'].includes(c)))special.push('structured DNE / ENR information (05)');
    if(b.secs.includes('IAT'))special.push('international details (10–16)');
    if(response)special.push('response details ('+details(b)+')');
    if(special.length)body.append(el('div','caption generated','Generated automatically · '+special.join(', ')));
    return el('div','transaction',repeat(e,'Entries',999999),body);
  }
  function batchCard(b,i){
    const subtotal=el('span','subtotal');
    const distribution=el('div','distribution');
    summaries.set(b,{subtotal,distribution});
    const title=el('div','heading',el('h2','','Batch '+String(i+1).padStart(2,'0')),subtotal,
      button('Duplicate','secondary',()=>{plan.batches.splice(i+1,0,JSON.parse(JSON.stringify(b)));render(i+1);},'Duplicate batch '+(i+1)),
      remove(plan.batches,i,'batch '+(i+1)));
    const kinds={payment:'Inbound',reversal:'Reversal',return:'Return',noc:'Noc'};
    if(plan.batches.length===1)kinds.adv='Accounting Advice (ADV)';
    const kind=pick(b,'kind','Batch type',kinds,()=>{
      const allowed=compatible(b);
      b.secs=b.secs.filter(c=>allowed.includes(c));
      if(!b.secs.length)b.secs=[allowed[0]];
      for(const e of b.entries)e.code=defaultReason(b.kind);
      render();
    });
    if(b.kind==='adv')title.querySelector('.secondary').disabled=true;
    const fields=el('div','grid batchFields',kind,
      field(b,'company','Company name','Random',{maxLength:16}),
      field(b,'companyId','Company ID','Random',{maxLength:10,pattern:'[A-Za-z0-9]{9,10}'}));
    const multiplier=repeat(b,'Batches',5000);
    const input=multiplier.querySelector('input');
    const minimum=Math.max(1,b.secs.length);
    input.min=String(minimum);
    input.onchange=()=>{
      if(b.repeat<minimum){
        b.repeat=minimum;
        input.value=String(b.repeat);
        update();
      }
    };
    multiplier.append(el('small','min', 'Min. '+minimum));
    const locked=b.kind==='reversal'?'REVERSAL':b.secs.length===1?({ENR:'AUTOENROLL',RCK:'REDEPCHECK'})[b.secs[0]]:null;
    fields.append(routing(b,'odfi','ODFI'),
      locked?field({description:locked},'description','Company entry description','',{readOnly:true}):
        field(b,'description','Company entry description','Random per batch',{maxLength:10}),
      field(b,'settlementDate','Settlement date','',{type:'date',required:true}));
    const header=el('div','batchHeader',multiplier,el('div','batchBody',fields,tags(b),distribution,
      more(b,'Effective entry date',field(b,'effective','Optional · defaults to creation date','',{type:'date'}))));
    return el('section','card batch',title,header,el('div','branch',...b.entries.map((e,k)=>transaction(b,e,k)),
      button('+  Add transaction','link',()=>{b.entries.push(entry(b.kind));render();main.querySelectorAll('.batch')[i].querySelector('.transaction:last-of-type input').focus();})));
  }
  const form=el('form','');
  const cards=el('div','cards');
  const error=el('div','error');
  error.setAttribute('role','alert');
  const totals=el('div','totals');
  totals.setAttribute('aria-live','polite');
  const generate=el('button','primary','Generate file →');
  generate.type='submit';
  const controls=el('fieldset','');
  function endpoint(label,id,name){
    return el('div','endpoint',el('span','caption',label),el('strong','',id),el('span','institution',name));
  }
  controls.append(el('section','card file',
    el('div','fileTitle',el('h2','','File header'),el('span','caption','Local date and time at generation · File ID '+fileHeader.modifier)),
    el('div','route',endpoint('Immediate origin',fileHeader.origin,fileHeader.originName),
      endpoint('Immediate destination',fileHeader.destination,fileHeader.destinationName))),
    cards,button('+  Add batch','addBatch',()=>{plan.batches.push(batch());render(plan.batches.length-1);}));
  form.append(controls,el('footer','',error,el('div','actions',totals,generate)));
  const restore=button('Restore defaults','restore',()=>{
    Object.assign(plan,defaults());
    render();
  });
  main.append(el('div','eyebrow','NACHA   /   TEST DATA'),el('div','pageTitle',el('h1','','Generate file'),restore),
    el('p','hint','Leave random fields blank for fresh values in each copy. Amounts default to $0.01–$5.00 unless the code requires zero.'),form);
  let busy=false;
  function update(){
    let batches=0,entries=0,returns=0,nocs=0,lines=2,warning='';
    const advice=plan.batches[0].kind==='adv';
    controls.querySelector('.addBatch').disabled=advice;
    for(const b of plan.batches){
      const n=copies(b);
      batches+=b.repeat;
      entries+=n*b.repeat;
      const {subtotal,distribution}=summaries.get(b);
      const size=b.secs.length;
      b.secs.forEach((sec,i)=>{
        const copies=Math.floor(b.repeat/size)+Number(i<b.repeat%size);
        const records=sec==='IAT'?(b.kind==='return'?9:8):
          (advice||families.none.includes(sec)&&b.kind!=='return'?1:2);
        lines+=copies*(2+n*records);
        const max=Math.floor(999999/records);
        if(n>max&&!warning)warning=sec+' allows '+fmt(max)+' transactions per batch with these addenda. Split across more batches.';
      });
      if(b.kind==='noc')nocs+=b.repeat*n;
      if(b.kind==='return')returns+=b.repeat*n;
      distribution.classList.toggle('limit',!size);
      distribution.textContent=!size?'Select at least one SEC code to generate this batch.':b.repeat<size?'Select at least '+size+' batches to include every SEC code.':
        b.secs.map((sec,i)=>sec+' × '+fmt(Math.floor(b.repeat/size)+Number(i<b.repeat%size))).join('  ·  ');
      subtotal.textContent=fmt(b.repeat)+' × '+fmt(n)+' = '+count(n*b.repeat,'transaction');
    }
    if(batches>5000||entries>(advice?9999:2000000))
      warning=advice?'Limit of 5,000 ADV batches and 9,999 entries':'Limit of 5,000 batches and 2,000,000 transactions';
    if(!warning&&lines>9999990)warning='File exceeds 999,999 blocks including addenda. Reduce entries or IAT batches.';
    const limit=!!warning;
    totals.replaceChildren(el('strong','',count(batches,'batch')+' · '+count(entries,'transaction')),
      el('small',limit?'limit':'',limit?warning:
        returns||nocs?count(returns,'return')+' (99) · '+count(nocs,'NOC')+' (98)':'Synthetic data only · Moov validates before saving'));
    const missing=plan.batches.findIndex(b=>!b.secs.length);
    if(missing>=0)totals.lastChild.replaceWith(el('small','limit','Choose an SEC code for batch '+(missing+1)+'.'));
    generate.disabled=busy||limit||!entries||missing>=0;
    restore.disabled=busy;
    controls.disabled=busy;
    generate.textContent=busy?'Generating…':'Generate file →';
  }
  function render(focus){
    summaries.clear();
    cards.replaceChildren(...plan.batches.map(batchCard));
    error.textContent='';
    update();
    if(focus!==undefined)cards.children[focus].querySelector('input').focus();
  }
  form.addEventListener('invalid',ev=>{
    const details=ev.target.closest('details');
    if(details)details.open=true;
  },true);
  form.onsubmit=event=>{
    event.preventDefault();
    if(generate.disabled)return;
    const data=JSON.parse(JSON.stringify(plan));
    for(const b of data.batches)for(const e of b.entries){
      if(groupsFor(b,e).some(g=>g.rules.some(rule=>rule.max>0))&&e.amount!=='')e.amountCents=Math.round(Number(e.amount)*100);
      if(!e.code)delete e.code;
      if(!editableMemo(b))delete e.memo;
      if(!b.secs.some(idSupported))delete e.individualId;
      if(b.secs.every(c=>['SHR','TRC','XCK'].includes(c)))delete e.name;
      delete e.amount;
    }
    for(const b of data.batches){
      if(b.kind==='reversal')b.description='REVERSAL';
      if(b.kind==='adv')b.kind='payment';
    }
    busy=true;
    error.textContent='';
    update();
    vscode.postMessage({type:'generate',plan:data});
  };
  window.addEventListener('message',({data})=>{
    if(data.type==='error')error.textContent=data.message;
    if(data.type==='done'){busy=false;update();}
  });
  render();
})();
