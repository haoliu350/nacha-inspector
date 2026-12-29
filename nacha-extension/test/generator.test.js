const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {execFileSync}=require('node:child_process');
const {JSDOM}=require('jsdom');

function generator(t){
  const {window}=new JSDOM('<main></main>',{runScripts:'outside-only'});
  t.after(()=>window.close());
  let sent;
  window.acquireVsCodeApi=()=>({postMessage:m=>sent=m});
  window.document.querySelector('main').dataset.reasons=encodeURIComponent(JSON.stringify(require('../out/codes.json')));
  window.eval(fs.readFileSync('media/generator.js','utf8'));
  const get=selector=>window.document.querySelector(selector);
  function set(selector,value){
    const node=get(selector);
    node.value=value;
    node.dispatchEvent(new window.Event(node.tagName==='SELECT'?'change':'input'));
  }
  function run(){
    get('.primary').click();
    assert.equal(sent?.type,'generate');
    const data=execFileSync('./bin/nacha',['build','-'],{input:JSON.stringify(sent.plan),maxBuffer:24000000});
    const report=JSON.parse(execFileSync('./bin/nacha',['validate','-'],{input:data}));
    assert.equal(report.valid,true);
    return {report,lines:data.toString().trimEnd().split('\n')};
  }
  return {get,set,run};
}

test('default multipliers expand through the webview and Moov to 50 × 200',t=>{
  const {get,set,run}=generator(t);
  assert.match(get('.totals').textContent,/1 batch · 1 transaction/);
  set('.batchHeader input','50');
  set('.transaction input','200');
  assert.match(get('.totals').textContent,/50 batches · 10,000 transactions/);
  const {report,lines}=run();
  assert.equal(report.entries,10000);
  assert.equal(report.control.batchCount,50);
  assert.equal(lines.length,20110);
  const traces=new Set(),descriptions=new Set(),ids=new Set(),names=new Set(),memos=new Set(),amounts=new Set();
  assert.equal(get('.file input'),null);
  assert.equal(lines[0].slice(3,23),' 065000090 691000134');
  assert.equal(lines[0].slice(33,34),'A');
  assert.equal(lines[0].slice(40,63),'CAPITAL ONE, NATIONAL A');
  assert.equal(lines[0].slice(63,86),'ASF APPLICATION SUPERVI');
  const date=get('.settlementDate input').value;
  const ordinal=(Date.parse(date)-Date.parse(date.slice(0,4)+'-01-01'))/86400000+1;
  assert.equal(lines[0].slice(23,29),date.slice(2).replaceAll('-',''));
  for(const line of lines){
    assert.equal(line.length,94);
    if(line[0]==='6'){
      assert.equal(line.slice(3,12),'031176110');
      assert.equal(line.slice(12,29).trim(),'41420185647');
      assert.equal(line.slice(79,87),'35506071');
      traces.add(line.slice(79));
      const amount=Number(line.slice(29,39));
      assert.ok(amount>=1 && amount<=500);
      amounts.add(amount);
      ids.add(line.slice(39,54));
      names.add(line.slice(54,76));
    }
    if(line[0]==='5'){
      assert.equal(line.slice(4,20).trim(),'Wells Fargo');
      assert.equal(line.slice(40,50),'121042882 ');
      assert.equal(line.slice(79,87),'35506071');
      assert.equal(line.slice(75,78),String(ordinal).padStart(3,'0'));
      descriptions.add(line.slice(53,63));
    }
    if(line.startsWith('705'))memos.add(line.slice(3,83));
  }
  assert.equal(traces.size,10000);
  assert.ok(ids.size>9900 && names.size>9900 && memos.size>9900 && descriptions.size>45 && amounts.size>450);
});

test('mixed rules preserve fixed values, duplicate independently and map SEC and addenda',t=>{
  const {get,set,run}=generator(t);
  get('.sec [aria-label=CTX]').click();
  get('.sec [aria-label=PPD]').click();
  set('.batchHeader input','1');
  set('.company input','MY COMPANY');
  set('.companyId input','A123456789');
  set('.amount input','19.99');
  set('.account input','00000123');
  set('.memo input','INVOICE 701');
  get('.branch .link').click();
  set('.transaction:nth-child(2) select','27');
  set('.transaction:nth-child(2) input','3');
  get('.secondary').click();
  set('.batch:nth-child(2) .kind select','return');
  set('.batch:nth-child(2) .batchHeader input','1');
  set('.batch:nth-child(2) .code select','R03');
  get('.addBatch').click();
  set('.batch:last-child .kind select','noc');
  set('.batch:last-child .code select','C03');
  const {report,lines}=run();
  assert.equal(report.control.batchCount,3);
  assert.equal(report.entries,9);
  assert.equal(report.addenda99,4);
  assert.equal(report.addenda98,1);
  assert.equal(lines[1].slice(50,53),'CTX');
  assert.equal(lines[1].slice(40,50),'A123456789');
  assert.equal(lines[2].slice(12,29).trim(),'00000123');
  assert.equal(lines[2].slice(29,39),'0000001999');
  assert.ok(lines[3].startsWith('705INVOICE 701'));
  assert.ok(lines.some(l=>l.startsWith('799R03')));
  assert.ok(lines.some(l=>l.startsWith('798C03')));
});

test('multiplication limits and deletion update totals',t=>{
  const {get,set}=generator(t);
  set('.batchHeader input','5000');
  set('.transaction input','400');
  assert.match(get('.totals').textContent,/2,000,000 transactions/);
  assert.equal(get('.primary').disabled,false);
  set('.transaction input','401');
  assert.ok(get('.primary').disabled);
  set('.transaction input','1');
  get('.branch .link').click();
  get('.transaction .remove').click();
  assert.match(get('.totals').textContent,/5,000 batches · 5,000 transactions/);
  assert.equal(get('.primary').disabled,false);
});

test('SEC tags enforce the minimum and share 30 batches across 3 codes',t=>{
  const {get,set,run}=generator(t);
  get('.sec [aria-label=CCD]').click();
  get('.sec [aria-label=CTX]').click();
  const repeat=get('.batchHeader input');
  assert.equal(repeat.min,'3');
  assert.equal(repeat.value,'3');
  set('.batchHeader input','1');
  repeat.onchange();
  assert.equal(repeat.value,'3');
  set('.batchHeader input','30');
  set('.transaction input','200');
  assert.match(get('.distribution').textContent,/PPD × 10.*CCD × 10.*CTX × 10/);
  const {report,lines}=run();
  assert.equal(report.entries,6000);
  const secs=lines.filter(l=>l[0]==='5').map(l=>l.slice(50,53));
  assert.deepEqual(secs,Array(10).fill(['PPD','CCD','CTX']).flat());
});

test('05 and 02 select compatible SEC codes and preserve the total for uneven splits',t=>{
  const {get,set,run}=generator(t);
  get('[aria-label="Addenda 02"]').click();
  get('[aria-label=MTE]').click();
  get('[aria-label=SHR]').click();
  set('.batchHeader input','5');
  set('.transaction input','2');
  set('.memo input','ABC');
  get('.branch .link').click();
  set('.transaction:nth-child(2) select','27');
  const {report,lines}=run();
  assert.equal(report.entries,15);
  assert.deepEqual(lines.filter(l=>l[0]==='5').map(l=>l.slice(50,53)),['PPD','POS','MTE','SHR','PPD']);
  assert.equal(lines.filter(l=>l.startsWith('705')).length,6);
  assert.equal(lines.filter(l=>l.startsWith('705ABC')).length,4);
  assert.equal(lines.filter(l=>l.startsWith('702')).length,9);
  lines.forEach((l,i)=>{if(l.startsWith('702'))assert.equal(l.slice(79),lines[i-1].slice(79));});
});

test('Return and Noc have independent batch counts, amounts, entry counts and codes',t=>{
  const {get,set,run}=generator(t);
  assert.deepEqual(Array.from(get('.kind select').options,o=>o.text),['Inbound','Reversal','Return','Noc','Accounting Advice (ADV)']);
  set('.kind select','return');
  assert.equal(get('[aria-label="Addenda 98"]'),null);
  assert.equal(get('.batchHeader input').value,'1');
  set('.code select','R02');
  set('.amount input','4.50');
  set('.batchHeader input','3');
  set('.transaction input',2);
  get('.addBatch').click();
  set('.batch:last-child .kind select','noc');
  assert.equal(get('.batch:last-child [aria-label="Addenda 99"]'),null);
  set('.batch:last-child .code select','C03');
  set('.batch:last-child .batchHeader input',2);
  set('.batch:last-child .transaction input',4);
  assert.match(get('.totals').textContent,/6 returns .*8 NOCs/);
  const {report,lines}=run();
  assert.equal(report.control.batchCount,5);
  assert.equal(report.addenda99,6);
  assert.equal(report.addenda98,8);
  assert.deepEqual(lines.filter(l=>l[0]==='7').map(l=>l.slice(1,6)),[...Array(6).fill('99R02'),...Array(8).fill('98C03')]);
  assert.deepEqual(lines.filter(l=>l[0]==='6').map(l=>Number(l.slice(29,39))),[...Array(6).fill(450),...Array(8).fill(0)]);
});

test('reversal keeps compatible inbound inputs and locks only its description',t=>{
  const {get,set,run}=generator(t);
  set('.description input','CUSTOM');
  set('.code select','27');
  set('.amount input','9.10');
  get('[aria-label=POS]').click();
  set('.kind select','reversal');
  assert.equal(get('.description input').readOnly,true);
  assert.equal(get('.description input').value,'REVERSAL');
  assert.equal(get('.code select').value,'27');
  assert.equal(get('[aria-label=POS]').getAttribute('aria-pressed'),'true');
  get('.secondary').click();
  set('.batch:last-child .kind select','payment');
  assert.equal(get('.batch:last-child .description input').value,'CUSTOM');
  const {lines}=run();
  assert.deepEqual(lines.filter(l=>l[0]==='5').map(l=>l.slice(53,63)),['REVERSAL  ','REVERSAL  ','CUSTOM    ','CUSTOM    ']);
  assert.ok(lines.filter(l=>l[0]==='6').every(l=>l.slice(29,39)==='0000000910'));
});

test('all supported reversal SEC codes validate and reflect their required direction',t=>{
  const {get,set,run}=generator(t);
  set('.kind select','reversal');
  get('.secHeading button').click();
  assert.equal(get('[aria-label=ENR]'),null);
  const {lines,report}=run();
  assert.equal(report.entries,20);
  for(const [i,line] of lines.entries()){
    if(line[0]!=='5')continue;
    assert.equal(line.slice(53,63),'REVERSAL  ');
    const sec=line.slice(50,53);
    if(sec==='CIE')assert.equal(lines[i+1].slice(1,3),'27');
    if(['TRX','TRC','ARC','BOC','POP','RCK','TEL','XCK'].includes(sec))assert.equal(lines[i+1].slice(1,3),'22');
  }
});

test('all 23 Moov SEC codes round trip from the UI across payment, response and advice files',t=>{
  const families=new Set();
  for(const kind of ['payment','return','noc','adv']){
    const {get,set,run}=generator(t);
    set('.kind select',kind);
    if(kind==='payment'||kind==='return')get('.secHeading button').click();
    if(kind==='adv')set('.code select','82');
    set('.transaction input','2');
    const {report,lines}=run();
    const secs=lines.filter(l=>l.startsWith('5')).map(l=>l.slice(50,53));
    secs.forEach(c=>families.add(c));
    assert.equal(new Set(secs).size,{payment:21,return:20,adv:1,noc:1}[kind]);
    assert.equal(report.entries,secs.length*2);
    assert.ok(lines.every(l=>l.length===94));
    if(kind==='return'){
      assert.equal(report.addenda98,0);
      assert.equal(report.addenda99,40);
    }else if(kind==='payment'){
      for(const code of ['02','05','10','11','12','13','14','15','16'])assert.ok(lines.some(l=>l.startsWith('7'+code)));
    }else if(kind==='noc')assert.equal(report.addenda98,2);
    else assert.ok(lines.some(l=>l.startsWith('682')));
  }
  assert.deepEqual([...families].sort(),'ACK ADV ARC ATX BOC CCD CIE COR CTX DNE ENR IAT MTE POP POS PPD RCK SHR TEL TRC TRX WEB XCK'.split(' '));
});

test('Return alone never creates COR batches',t=>{
  const {get,set,run}=generator(t);
  set('.kind select','return');
  set('.transaction input',100);
  assert.match(get('.totals').textContent,/100 returns .*0 NOCs/);
  const {report}=run();
  assert.equal(report.addenda99,100);
  assert.equal(report.addenda98,0);
  assert.equal(report.entries,100);
});

test('Select None clears only its batch and blocks generation until an SEC is selected',t=>{
  const {get,set,run}=generator(t);
  set('.company input','STILL HERE');
  set('.transaction input',3);
  get('.addBatch').click();
  get('.secHeading button').click();
  get('.clearSec').click();
  assert.equal(get('.batch:first-child .sec [aria-pressed=true]'),null);
  assert.ok(get('.batch:last-child .sec [aria-label=PPD][aria-pressed=true]'));
  assert.equal(get('.company input').value,'STILL HERE');
  assert.equal(get('.transaction input').value,'3');
  assert.equal(get('.batchHeader input').value,'21');
  assert.ok(get('.primary').disabled);
  assert.match(get('.totals').textContent,/Choose an SEC/);
  get('.sec [aria-label=CCD]').click();
  assert.equal(run().report.entries,64);
});

test('Restore defaults resets header, templates, multipliers and SEC selections',t=>{
  const {get,set,run}=generator(t);
  const date=get('.settlementDate input').value;
  set('.odfi input','123');
  set('.settlementDate input','2000-05-20');
  set('.company input','EDITED');
  set('.individualId input','EDITED');
  set('.account input','123');
  set('.kind select','return');
  set('.batchHeader input',3);
  set('.transaction input',10);
  get('.branch .link').click();
  get('.addBatch').click();
  get('.clearSec').click();
  get('.restore').click();
  assert.equal(get('.settlementDate input').value,date);
  assert.equal(get('.odfi input').value,'35506071');
  assert.equal(get('.company input').value,'Wells Fargo');
  assert.equal(get('.companyId input').value,'121042882');
  assert.equal(get('.individualId input').value,'');
  assert.equal(get('.account input').value,'41420185647');
  assert.equal(get('.rdfi input').value,'03117611');
  assert.equal(get('.kind select').value,'payment');
  assert.ok(get('.sec [aria-label=PPD][aria-pressed=true]'));
  assert.equal(get('.batch:nth-child(2)'),null);
  const {report}=run();
  assert.equal(report.entries,1);
  assert.equal(report.control.batchCount,1);
});

test('both reason menus match Moov, including the special response layouts',t=>{
  const catalog=JSON.parse(execFileSync('./bin/nacha',['codes']));
  for(const [kind,code,total] of [['return','R69',71],['return','R77',71],['noc','C69',20],['noc','C14',20]]){
    const {get,set,run}=generator(t);
    set('.kind select',kind);
    const options=Array.from(get('.code select').options,o=>o.value);
    assert.deepEqual(options,Object.keys(catalog[kind]));
    assert.equal(options.length,total);
    set('.code select',code);
    assert.equal(get('.reasonText').textContent,catalog[kind][code]);
    const {report,lines}=run();
    assert.equal(lines[3].slice(3,6),code);
    assert.equal(report[kind==='return'?'addenda99':'addenda98'],1);
  }
});

test('transaction choices respond to SEC, reversal direction and prenote amounts',t=>{
  const {get,set,run}=generator(t);
  const choices=()=>Array.from(get('.txnPicker select').options,o=>Number(o.value));
  const sec=code=>{get('.clearSec').click();get('.sec [aria-label='+code+']').click();};
  assert.deepEqual(choices(),[22,23,27,28,32,33,37,38,42,43,47,48,52,53]);
  set('.amount input','25.99');
  set('.txnPicker select','33');
  assert.equal(get('.amount .fixed').textContent,'0.00');
  set('.txnPicker select','32');
  assert.equal(get('.amount input').value,'25.99');
  sec('ACK');
  assert.deepEqual(choices(),[24,34]);
  sec('DNE');
  assert.deepEqual(choices(),[23,33]);
  sec('MTE');
  assert.ok(!choices().includes(23));
  sec('CIE');
  assert.ok(choices().includes(32)&&!choices().includes(37));
  set('.kind select','reversal');
  assert.ok(!choices().includes(32)&&choices().includes(37)&&choices().includes(55));
  set('.txnPicker select','55');
  const {lines}=run();
  assert.equal(lines[2].slice(1,3),'55');
  assert.equal(lines[1].slice(1,4),'225');
});

test('multi-SEC choices set independent amounts and service classes',t=>{
  const {get,set,run}=generator(t);
  for(const sec of ['CTX','CCD','ARC','RCK'])get('.sec [aria-label='+sec+']').click();
  assert.equal(get('.amount input').max,'2500');
  set('.amount input','18.75');
  set('[aria-label="Transaction code for PPD"]','32');
  set('[aria-label="Transaction code for CTX, CCD"]','49');
  set('[aria-label="Transaction code for ARC, RCK"]','47');
  const {lines}=run();
  const headers=lines.filter(l=>l.startsWith('5'));
  assert.deepEqual(headers.map(l=>l.slice(1,4)),['220','225','225','225','225']);
  const entries=lines.filter(l=>l.startsWith('6'));
  assert.deepEqual(entries.map(l=>l.slice(1,3)),['32','49','49','47','47']);
  assert.deepEqual(entries.map(l=>Number(l.slice(29,39))),[1875,0,0,1875,1875]);
});

test('return and NOC transaction codes coexist with independent reason codes',t=>{
  const {get,set,run}=generator(t);
  set('.kind select','return');
  set('.code select','R02');
  set('.txnPicker select','31');
  set('.amount input','0');
  get('.addBatch').click();
  set('.batch:last-child .kind select','noc');
  set('.batch:last-child .code select','C04');
  set('.batch:last-child .txnPicker select','46');
  const {lines}=run();
  assert.deepEqual(lines.filter(l=>l.startsWith('6')).map(l=>l.slice(1,3)),['31','46']);
  assert.deepEqual(lines.filter(l=>l.startsWith('7')).map(l=>l.slice(3,6)),['R02','C04']);
});

test('mixed service class and every ADV choice are available',t=>{
  const {get,set,run}=generator(t);
  set('.kind select','adv');
  assert.deepEqual(Array.from(get('.txnPicker select').options,o=>Number(o.value)),[81,82,83,84,85,86,87,88]);
  set('.txnPicker select','88');
  set('.kind select','payment');
  set('.txnPicker select','52');
  get('.branch .link').click();
  set('.transaction:nth-child(2) .txnPicker select','37');
  const {lines}=run();
  assert.equal(lines[1].slice(1,4),'200');
  assert.deepEqual(lines.filter(l=>l.startsWith('6')).map(l=>l.slice(1,3)),['52','37']);
});

test('entry overrides, full routing numbers, and independent settlement dates survive serialization',t=>{
  const {get,set,run}=generator(t);
  set('.settlementDate input','2028-12-31');
  set('.effective input','2028-12-30');
  set('.odfi input','021000021');
  set('.rdfi input','031300012');
  set('.individualId input','00000123');
  set('.name input','TEST USER');
  set('.memo input','TEST INVOICE 13');
  set('.description input','PAYROLL');
  set('.amount input','500.50');
  get('[aria-label=IAT]').click();
  const {lines}=run();
  for(const h of lines.filter(l=>l.startsWith('5'))){
    assert.equal(h.slice(53,63).trim(),'PAYROLL');
    assert.equal(h.slice(69,78),'281230366');
    assert.equal(h.slice(79,87),'02100002');
  }
  assert.equal(lines[2].slice(3,12),'031300012');
  assert.equal(lines[2].slice(29,39),'0000050050');
  assert.equal(lines[2].slice(39,54).trim(),'00000123');
  assert.equal(lines[2].slice(54,76).trim(),'TEST USER');
  assert.equal(lines[3].slice(3,83).trim(),'TEST INVOICE 13');
  assert.ok(lines.find(l=>l.startsWith('715')).includes('00000123'));
  assert.ok(lines.find(l=>l.startsWith('710')).includes('TEST USER'));
});

test('required SEC descriptions and structured payment information override random data',t=>{
  const {get,set,run}=generator(t);
  set('.description input','CUSTOM');
  set('.memo input','MANUAL');
  for(const c of ['DNE','ENR','RCK'])get('[aria-label='+c+']').click();
  const {lines}=run();
  assert.deepEqual(lines.filter(l=>l[0]==='5').map(l=>l.slice(53,63).trim()),['CUSTOM','CUSTOM','AUTOENROLL','REDEPCHECK']);
  assert.ok(lines.some(l=>l.startsWith('705DATE OF DEATH*')));
  assert.ok(lines.some(l=>l.startsWith('70522*03117611*0*41420185647*')));
});

test('batch and file record limits include addenda and SEC rotation',t=>{
  const {get,set}=generator(t);
  set('.transaction input','499999');
  assert.equal(get('.primary').disabled,false);
  set('.transaction input','500000');
  assert.ok(get('.primary').disabled);
  assert.match(get('.totals').textContent,/499,999 transactions per batch/);
  set('.transaction input','100000');
  get('.sec [aria-label=IAT]').click();
  set('.batchHeader input','20');
  assert.ok(get('.primary').disabled);
  assert.match(get('.totals').textContent,/999,999 blocks/);
  set('.batchHeader input','19');
  assert.equal(get('.primary').disabled,false);
});
