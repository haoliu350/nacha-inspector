(() => {
  const vscode = acquireVsCodeApi();
  const app = document.getElementById('app');
  const titles = {fileHeader:'File header', batchHeader:'Batch header',entry:'Entry detail',
    iatReturn:'IAT return · Addenda 99',return:'Return · Addenda 99',noc:'Notification of change · Addenda 98',
    batchControl:'Batch footer · Control',fileControl:'File footer · Control',iatNoc:'IAT notification of change · 98',
    refused:'Refused change · 98',dishonored:'Dishonored return · 99',contested:'Contested return · 99',
    genericAddenda:'Addenda',addenda05:'Payment information · Addenda 05',padding:'Block padding',raw:'Unmapped record'};
  const labels = {customerSSN:'Customer SSN',paymentAmount:'Reported amount',classification:'Enrollee classification',
    originalTrace:'Original trace',checkSerial:'Check serial number',rdfi:'RDFI identification',odfi:'ODFI identification',account:'Account number',
    individualId:'Individual ID',companyId:'Company ID',sec:'SEC code',trace:'Trace number',
    originalDFI:'Original RDFI',reason:'Return reason',hash:'Entry hash',name:'Receiver name',
    destination:'Immediate destination',origin:'Immediate origin',date:'Creation date',time:'Creation time',
    entryAddendaCount:'Entries + addenda', status:'Originator status'};
  const label = key => labels[key] || key[0].toUpperCase()+key.slice(1).replace(/[A-Z]/g, x=>' '+x.toLowerCase());
  const money = cents => /^\d+$/.test(cents)
    ? '$'+(BigInt(cents)/100n).toLocaleString('en-US')+'.'+cents.padStart(2,'0').slice(-2) : '—';
  const positions = f => f.start===f.end ? String(f.start) : f.start+'–'+f.end;
  function decode(f,row,i) {
    if(i===2 && row.reason) return row.reason;
    const text = f.raw.trim();
    if (['debit','credit','amount','taxAmount','originalAmount'].includes(f.name)) return money(text);
    if (f.name==='dateOfDeath' && /^\d{6}$/.test(text)) {
      const parts=text.match(/../g);
      if (row.format!=='DNE') parts.push(parts.shift());
      return parts.join('/')+' (MM/DD/YY)';
    }
    if (f.name==='paymentAmount' && /^\d+\.\d{2}$/.test(text)) return '$'+text;
    if (f.name==='serviceClass') return ({200:'Mixed debits and credits',220:'Credits only',225:'Debits only',280:'Accounting advice'})[text];
    if (['batchCount','blockCount','entryAddendaCount','batchNumber','addendaCount'].includes(f.name) && /^0[0-9]+$/.test(text)) return Number(text).toLocaleString('en-US');
    if (f.name==='transactionCode' && /^8[1-8]$/.test(text)){
      return ['Credit for debits originated','Debit for credits originated','Credit for credits received',
        'Debit for debits received','Credit for rejected credits','Debit for rejected debits','Credit summary','Debit summary'][Number(text)-81];
    }
    if (f.name==='transactionCode' && /^(?:[234][12346789]|5[1-6])$/.test(text)) {
      const account={2:'Checking',3:'Savings',4:'General ledger',5:'Loan'}[text[0]];
      return account+' '+({1:'credit return / NOC',2:'credit',3:'credit prenote',4:'zero-dollar credit remittance',
        5:'debit reversal',6:'debit return / NOC',7:'debit',8:'debit prenote',9:'zero-dollar debit remittance'})[text[1]];
    }
    if (f.name==='addendaIndicator') return text==='1' ? 'Addenda present' : text==='0' ? 'No addenda' : '';
    return '';
  }
  function el(tag,cls,text) {
    const node=document.createElement(tag);
    if(cls) node.className=cls;
    if(text!==undefined) node.textContent=text;
    return node;
  }
  function button(text,title,click) {
    const b=el('button','',text);
    b.title=title;
    b.setAttribute('aria-label',title);
    b.onclick=click;
    return b;
  }
  // Render controls explicitly so tabs, bidi marks and invisible separators
  // cannot change the apparent order of the payment information.
  function visible(raw) {
    const safe=raw.replace(/[\p{Cc}\p{Cf}\u00a0\u2028\u2029]/gu,
      c=>'⟨U+'+c.codePointAt(0).toString(16).toUpperCase().padStart(4,'0')+'⟩');
    return spaces ? safe.replaceAll(' ','·') : safe.replace(/^ +| +$/g,'') || '—';
  }
  let spaces=false, state, expanded={};
  function validation(s,top){
    const report=s.report;
    if(s.large)top.append(el('span','muted','Indexed · read-only'));
    if(s.large && !report){
      const check=button(s.checking?'Checking…':'Check file','Validate entire saved file with Moov',()=>
        vscode.postMessage({type:'check',generation:s.generation}));
      check.disabled=!!s.checking;
      check.title='Full validation may use several GB of memory.';
      top.append(check);
      if(s.checkError)app.append(el('p','invalid',s.checkError));
      return;
    }
    const valid=report?.valid ?? s.valid;
    if(report?.sourceCount){
      top.append(el('span','invalid',valid?'Moov passed · source warnings':'Moov validation failed'));
      findings(s,report.sourceCount,report.sourceIssues,'Source warnings','Checked original characters before parsing.', 'source');
    }else top.append(el('span',valid?'valid':'invalid',valid?'✓ Moov validated':'Moov validation failed'));
    if(!report?.count)return;
    const status=report.recovery==='partial'?'Structural errors remain · showing original records':
      report.recovery==='relaxed'?'Readable with validation skipped':'File parsed · checks failed';
    findings(s,report.count,report.issues,status,'One error can trigger others. Batch errors may point to the footer where Moov detected them.', 'moov');
  }
  function findings(s,count,items,status,note,key){
    const box=el('details','diagnostics');
    box.append(el('summary','',count+' reported issue'+(count===1?'':'s')+' · '+status));
    box.open=expanded[key] ?? count<=4;
    box.ontoggle=()=>{if(box.isConnected)expanded[key]=box.open;};
    const limit=items.length<count?'Showing the first '+items.length+'. ':'';
    box.append(el('p','muted',limit+note));
    const list=el('div','findings');
    for(const f of items){
      const linked=f.record>0 && f.record<=s.count;
      const text=(linked?'Record '+f.record:'File')+(f.field?' · '+label(f.field):f.column?' · Column '+f.column:'')+' — '+f.message;
      list.append(linked?button(text,text,()=>vscode.postMessage({type:'go',generation:s.generation,
        index:f.record-1,field:0,fieldName:f.field,issueColumn:f.column})):el('p','',text));
    }
    box.append(list);
    app.append(box);
  }
  function render(s) {
    const focus=document.activeElement?.getAttribute('aria-label');
    app.replaceChildren();
    if(s.status){app.append(el('p','',s.status));return;}
    const {current,selected,records,first,count,summary,generation}=s;
    const go=(index,field=0)=>vscode.postMessage({type:'go',generation,index,field});
    const top=el('header');
    top.append(el('strong','filename',s.file));
    app.append(top);
    validation(s,top);
    const stats=el('section','stats');
    for(const [key,value] of [['Batches',summary.batches.length],['Entries',summary.entries],['Returns',summary.returns],['NOCs',summary.nocs],['Debits',money(summary.debit)],['Credits',money(summary.credit)]]){
      const item=el('div');
      item.append(el('small','',key),el('strong','',value));
      stats.append(item);
    }
    const batches=el('section','batches');
    const pick=el('select');
    pick.setAttribute('aria-label','Batch number and entry count');
    for(const batch of summary.batches){
      const text=['Batch '+(batch.number||'—'),batch.entries+' '+(batch.entries===1?'entry':'entries'),
        batch.sec,batch.reversal ? 'REVERSAL' : '',batch.company].filter(Boolean).join(' · ');
      const option=el('option','',text);
      option.value=batch.header;
      option.selected=batch.header<=current;
      pick.append(option);
    }
    pick.onchange=()=>go(Number(pick.value));
    const batch=summary.batches[pick.selectedIndex];
    if(batch){pick.title=pick.selectedOptions[0].textContent;batches.append(pick);}
    const links=el('div','links');
    for(const [title,index] of [['File header',summary.header],['Batch header',batch?.header],
      ['Batch footer',batch?.footer],['File footer',summary.footer]]){
      if(index>=0){
        const link=button(title,title,()=>go(index));
        link.setAttribute('aria-pressed',String(index===current));
        links.append(link);
      }
    }
    batches.append(links);
    if(batch?.reversal && current>=batch.header && (batch.footer<0 || current<=batch.footer)){
      batches.append(el('strong','reversal','REVERSAL · Batch '+batch.number));
    }
    const nav=el('nav');
    const prev=button('‹','Previous record',()=>go(current-1)), next=button('›','Next record',()=>go(current+1));
    prev.disabled=current===0;
    next.disabled=current===count-1;
    const jump=el('input');
    jump.type='number';jump.min='1';jump.max=count;jump.value=current+1;
    jump.setAttribute('aria-label','Record number');
    jump.onkeydown=e=>{if(e.key==='Enter' && jump.checkValidity())go(Number(jump.value)-1);};
    nav.append(prev,next,el('span','','Record'),jump,el('span','','of '+count));
    nav.append(button(spaces?'Hide spaces':'Show spaces','Toggle visible spaces',()=>{spaces=!spaces;render(state);}));
    app.append(stats,batches,nav);
    if(s.sourceRange){
      const [a,b]=s.sourceRange;
      const bar=el('section','links');
      bar.append(el('span','muted','Synced source · records '+a+'–'+b),
        button('Show source','Show synchronized source',()=>go(current,selected)));
      app.append(bar);
    }
    const page=s.addenda;
    if(page && (page.total || page.notice)){
      const bar=el('section','addendaBar');
      bar.append(el('strong','',page.total.toLocaleString('en-US')+' attached addenda'));
      if(page.total>page.size){
        const back=button('‹','Previous addenda page',()=>go(first+1+page.offset-page.size));
        const more=button('›','Next addenda page',()=>go(first+1+page.offset+page.size));
        back.disabled=!page.offset;
        more.disabled=page.offset+page.size>=page.total;
        const number=el('input');
        number.type='number';number.min=1;number.max=page.total;
        number.value=Math.max(1,current-first);
        number.setAttribute('aria-label','Jump to addenda number');
        number.onkeydown=e=>{
          if(e.key==='Enter' && number.value && number.checkValidity())go(first+Number(number.value));
        };
        bar.append(back,el('span','', (page.offset+1)+'–'+Math.min(page.total,page.offset+page.size)),more,
          el('span','','Go to'),number);
      }
      app.append(bar);
      if(page.notice)app.append(el('p',page.reply?'muted':'invalid',page.notice));
    }
    records.forEach((row,offset)=>{
      const index=first+offset+(offset ? page.offset : 0);
      const title=el('section','title');
      const heading=titles[row.layout] || titles[row.kind] || 'Addenda '+row.layout.slice(-2);
      title.append(el('h2','',heading+(offset && page.total>1?' · #'+(index-first):'')),el('span','muted','Line '+row.line+(row.column>1?' · column '+row.column:'')));
      if(s.large){
        const source=el('pre','source');
        row.fields.forEach((f,i)=>{
          const span=el(index===current && selected===i?'mark':'span','',f.raw);
          source.append(span);
        });
        title.append(source);
      }
      const fields=el('section','fields');
      const headings=el('div','grid headings');
      for(const name of ['Field','Position','Width','Raw value']) headings.append(el('small','',name));
      fields.append(headings);
      const all=row.fields.concat(row.details || []);
      all.forEach((f,i)=>{
        if(i===row.fields.length)fields.append(el('h3','subfields',row.format==='NOC'?'Corrected fields':row.format+' payment details'));
        const b=button('',label(f.name)+' · columns '+positions(f),()=>go(index,i));
        b.className='grid field';
        const issue=s.report?.issues?.find(x=>x.record===index+1 && x.field===f.name)
          || s.report?.sourceIssues?.find(x=>x.record===index+1 && x.column>=f.start && x.column<=f.end);
        if(issue){
          b.classList.add('flagged');
          b.title+=' — '+issue.message;
        }
        b.setAttribute('aria-pressed',String(index===current && i===selected));
        const value=el('span','value');
        value.append(el('code','',visible(f.raw)));
        const decoded=decode(f,row,i);
        if(decoded)value.append(el('span','decoded',decoded));
        b.append(el('span','',label(f.name)),el('span','position',positions(f)),el('span','muted',f.end-f.start+1),value);
        fields.append(b);
      });
      app.append(title);
      if(row.warning)app.append(el('p','invalid',row.warning));
      app.append(fields);
    });
    app.append(el('p','muted','Positions start at 1 within each record. Select a field to highlight it in the source.'));
    if(focus) {
      const active=app.querySelector('.field[aria-pressed=true]');
      const target=focus.includes(' · columns ') ? active :
        [...app.querySelectorAll('[aria-label]')].find(x=>x.getAttribute('aria-label')===focus);
      target?.focus({preventScroll:true});
    }
    app.querySelector('.field[aria-pressed=true]')?.scrollIntoView?.({block:'nearest'});
  }
  window.addEventListener('message',event=>{state=event.data;render(state);
    if(state.large){
      const generation=state.generation;
      requestAnimationFrame(()=>requestAnimationFrame(()=>vscode.postMessage({type:'painted',generation})));
    }
  });
  vscode.postMessage({type:'ready'});
})();
