import { execFile } from 'node:child_process';

export interface Field { name: string; start: number; end: number; raw: string }
export interface Row { format?:string; reason?:string; details?:Field[]; warning?:string; kind: string; line: number; column: number; layout: string; fields: Field[] }
interface Finding {record:number; column?:number;field?:string;message:string}
export interface Report {
  valid: boolean;
  recovery?: 'relaxed'|'partial';
  count: number;
  issues?: Finding[];
  sourceIssues?: Finding[];
  sourceCount?: number;
}
export interface Inspection extends Report { records: Row[] }

export function diagnose(binary:string,path:string,signal:AbortSignal):Promise<Report>{
  return new Promise((resolve,reject)=>{
    execFile(binary,['diagnose',path],{signal,timeout:120000,encoding:'utf8',
      env:{...process.env,GOMEMLIMIT:'3200MiB'}},(error,stdout)=>{
      if(error)return reject(Error('Validation could not finish. Check available memory and file access.'));
      try{resolve(JSON.parse(stdout));}catch{reject(Error('Invalid validation response.'));}
    });
  });
}

export function fieldIndex(row:Row|undefined,name?:string,column?:number){
  return Math.max(0,row?.fields.findIndex(f=>column ? f.start<=column && f.end>=column : f.name===name) ?? -1);
}

export function inspect(binary:string,text:string,signal:AbortSignal):Promise<Inspection>;
export function inspect(binary:string,text:string,signal:AbortSignal,mode:'positions'):Promise<{records:Row[]}>;

export function inspect(binary: string, text: string, signal: AbortSignal, mode="viewer"): Promise<{records:Row[]}> {
  return new Promise((resolve, reject) => {
    const child = execFile(binary, [mode, '-'], {
      signal, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024, timeout: 30000
    }, (err, stdout) => {
      if (err) return reject(new Error(err.code === 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER'
        ? 'This file exceeds the 64 MB inspection output limit.'
        : 'Could not run the bundled NACHA engine. Check the extension platform and installation.'));
      try { resolve(JSON.parse(stdout)); } catch { reject(new Error('Invalid inspection response.')); }
    });
    child.stdin!.on('error', () => reject(new Error('The engine stopped reading the document.')));
    child.stdin!.end(text);
  });
}

// VS Code uses zero-based UTF-16 offsets, including on unsupported raw records.
export function bounds(row: Row, field: Field) {
  let start = row.column - 1;
  for (const f of row.fields) {
    if (f.start >= field.start) break;
    if (field.start <= f.end) {
      start += Array.from(f.raw).slice(0,field.start-f.start).join('').length;
      break;
    }
    start += f.raw.length;
  }
  return { line: row.line - 1, start, end: start + field.raw.length };
}

export function locate(rows: Row[], line: number, column: number) {
  let lo = 0, hi = rows.length;
  while (lo < hi) {
    const mid = (lo + hi) >>> 1;
    const row = rows[mid];
    if (row.line - 1 < line || (row.line - 1 === line && row.column - 1 <= column)) lo = mid + 1;
    else hi = mid;
  }
  const index = lo - 1, row = rows[index];
  if (!row || row.line !== line + 1) return;
  const detail = row.details?.findIndex(f => {
    const b=bounds(row,f);
    return column>=b.start && column<b.end;
  }) ?? -1;
  if (detail>=0) return {index,field:row.fields.length+detail};
  const field = row.fields.findIndex(f => column < bounds(row, f).end);
  return { index, field: field < 0 ? row.fields.length - 1 : field };
}

interface Batch {
  reversal:boolean;
  header: number; footer: number; entries: number; number: string; sec: string; company: string;
}

export function summarize(rows: Row[]) {
  const batches: Batch[] = [];
  let batch: Batch | undefined;
  let entries=0, returns=0, nocs=0, header=-1, footer=-1;
  let debit='', credit='';
  rows.forEach((row,i) => {
    const value = (name:string) => row.fields.find(f => f.name===name)?.raw.trim() ?? '';
    switch (row.kind) {
      case 'fileHeader': header=i; batch=undefined; break;
      case 'batchHeader':
        batch={reversal:value('description')==='REVERSAL',header:i,footer:-1,number:value('batchNumber'),sec:value('sec'),
          company:value('companyName') || value('originatorIdentification'),entries:0};
        batches.push(batch);
        break;
      case 'entry':
        entries++;
        if (batch) batch.entries++;
        break;
      case 'addenda':
        if (value('addendaType')==='99') returns++;
        if (value('addendaType')==='98') nocs++;
        break;
      case 'batchControl':
        if (batch) batch.footer=i;
        batch=undefined;
        break;
      case 'fileControl':
        footer=i;
        debit=value('debit');
        credit=value('credit');
        batch=undefined;
    }
  });
  return { batches,entries,returns,nocs,header,footer,debit,credit };
}

// Limit DOM work and extension-to-webview traffic even for 9,999 addenda.
const PAGE_SIZE=10;
export function group(rows:Row[], current:number) {
  let first=current;
  while (first>0 && rows[first].kind==='addenda') first--;
  if (rows[first].kind!=='entry') return {first:current, records:[rows[current]]};
  let end=first+1, reply=false;
  while (rows[end]?.kind==='addenda') {
    if (['return','dishonored','contested'].includes(rows[end].layout)) reply=true;
    end++;
  }
  const total=end-first-1;
  const offset=Math.floor(Math.max(0,current-first-1)/PAGE_SIZE)*PAGE_SIZE;
  const start=first+1+offset;
  const page=rows.slice(start,Math.min(end,start+PAGE_SIZE));
  const declared=rows[first].fields.find(f=>f.name==='addendaCount')?.raw;
  let notice='';
  if (declared!==undefined) {
    if (!/^\d{4}$/.test(declared)) notice='Addenda count must contain four digits.';
    else if (reply) notice='Original addenda count '+declared+' is carried over on this return.';
    else if (Number(declared)!==total) notice='Declared '+declared+' addenda, found '+total+'.';
  }
  if (total>9999 && declared!==undefined) notice='More than 9,999 attached addenda.';
  return {first,records:[rows[first],...page],addenda:{total,offset,size:PAGE_SIZE,notice,reply}};
}
