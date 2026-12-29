import {open,FileHandle,stat as pathStat} from 'node:fs/promises';
import {inspect, summarize} from './engine';

// Keep a one-byte record type index. Field parsing stays in the Go engine.
export async function indexFile(path:string, signal:AbortSignal) {
  const handle=await open(path,'r');
  try {
    const stat=await handle.stat();
    if(!stat.isFile()) throw Error('Choose a regular file.');
    const head=Buffer.alloc(96);
    await handle.read(head,0,96,0);
    const stride=head[94]===10?95:head[94]===13 && head[95]===10?96:94;
    const count=Math.ceil(stat.size/stride);
    if(!count || count>102000010) throw Error('Unsupported record count.');
    const kinds=Buffer.alloc(count);
    const summary:ReturnType<typeof summarize>={batches:[],entries:0,returns:0,nocs:0,header:-1,footer:-1,debit:'',credit:''};
    const block=Buffer.alloc(stride*16384);
    const batches=summary.batches;
    for(let base=0;base<count;base+=16384){
      signal.throwIfAborted();
      const length=Math.min(block.length,stat.size-base*stride);
      await readAll(handle,block,length,base*stride);
      for(let p=0;p<length;p+=stride){
        const index=base+p/stride;
        if(p+94>length || (p+94<length && stride>94 &&
          (block[p+stride-1]!==10 || (stride===96 && block[p+94]!==13))))
          throw Error('Large file mode requires 94-byte records and consistent line endings.');
        const field=(a:number,b:number)=>block.toString('utf8',p+a,p+b).trim();
        const batch=batches[batches.length-1];
        const type=kinds[index]=block[p];
        switch(type){
          case 49: summary.header=index;break;
          case 53:
            if(batches.length>=5000) throw Error('Large file mode supports up to 5,000 batches.');
            batches.push({header:index,footer:-1,number:field(87,94),sec:field(50,53),
              company:field(50,53)==='IAT'?field(40,50):field(4,20),entries:0,reversal:field(53,63)==='REVERSAL'});
            break;
          case 54: summary.entries++;if(batch)batch.entries++;break;
          case 55:
            if(block[p+1]===57){
              if(block[p+2]===57)summary.returns++;
              if(block[p+2]===56)summary.nocs++;
            }
            break;
          case 56: if(batch)batch.footer=index;break;
          case 57:
            if(field(0,94)!=='9'.repeat(94)){
              summary.footer=index;
              const adv=batch?.sec==='ADV';
              summary.debit=field(31,adv?51:43);
              summary.credit=field(adv?51:43,adv?71:55);
            }
            break;
          default:break; // Keep unknown fixed-width records available as raw text.
        }
      }
    }
    async function checkVersion(){
      const now=await pathStat(path);
      if(now.ino!==stat.ino||now.dev!==stat.dev||now.mtimeMs!==stat.mtimeMs||now.size!==stat.size)throw Error('File changed. Reopen to refresh the index.');
    }
    // A small virtual document gives VS Code a real cursor even when it
    // excludes the full file from extension-host synchronization.
    async function source(first:number,last:number){
      if(!Number.isInteger(first)||!Number.isInteger(last)||first<0||last>=count||
        last<first||last-first>=SOURCE_ROWS) throw Error('Invalid source range.');
      await checkVersion();
      const data=Buffer.alloc((last-first)*stride+94);
      await readAll(handle,data,data.length,first*stride);
      if(!data.every(c=>c<128))throw Error('Large file mode requires ASCII records.');
      const text=data.toString('ascii');
      return stride===94?text.match(/.{94}/g)!.join('\n'):text;
    }
    async function record(i:number){
      const b=Buffer.alloc(94);
      await readAll(handle,b,94,i*stride);
      if(!b.every(c=>c<128))throw Error('Large file mode requires ASCII records.');
      return b.toString('ascii');
    }
    async function page(binary:string,current:number){
      if(!Number.isInteger(current)||current<0||current>=count) throw Error('Invalid record number.');
      await checkVersion();
      let first=current;
      while(first>0 && kinds[first]===55)first--;
      let end=first+1;
      if(kinds[first]===54){while(end<count && kinds[end]===55)end++;}
      else{first=current;end=current+1;}
      const total=end-first-1;
      const offset=Math.floor(Math.max(0,current-first-1)/10)*10;
      const indices=[first];
      for(let i=first+1+offset;i<Math.min(end,first+1+offset+10);i++)indices.push(i);
      const batch=batches.slice().reverse().find(b=>b.header<=first);
      const lines=await Promise.all(indices.map(record));
      if(batch && batch.header!==first) lines.unshift(await record(batch.header));
      const result=await inspect(binary,lines.join('\n'),signal,'positions');
      const records=result.records.slice(-indices.length);
      records.forEach((r,i)=>{r.line=stride===94?1:indices[i]+1;r.column=stride===94?indices[i]*94+1:1;});
      return {first,records,addenda:{total,offset,size:10},summary,current,count,large:true};
    }
    return {checkVersion,page,source,stride,close:()=>handle.close(),count,summary};
  }catch(err){await handle.close();throw err;}
}
async function readAll(handle:FileHandle,b:Buffer,n:number,pos:number){
  let used=0;
  while(used<n){
    const {bytesRead}=await handle.read(b,used,n-used,pos+used);
    if(!bytesRead)throw Error('Unexpected end of file.');
    used+=bytesRead;
  }
}

export const SOURCE_ROWS=20000;
export type Index=Awaited<ReturnType<typeof indexFile>>;
export type Page=Awaited<ReturnType<Index['page']>>;

export function sourceWindow(current:number,count:number){
  const first=Math.max(0,Math.min(current-Math.floor(SOURCE_ROWS/2),count-SOURCE_ROWS));
  return {first,last:Math.min(count,first+SOURCE_ROWS)-1};
}

export function recordAt(page:Page,current:number){
  const offset=current-page.first;
  if(offset===0)return page.records[0];
  if(offset<=page.addenda.offset)return undefined;
  return page.records[offset-page.addenda.offset];
}

export function fieldAt(row:Page['records'][number], column:number){
  const nested=row.details?.findIndex(f=>column>=f.start-1 && column<f.end)??-1;
  if(nested>=0)return row.fields.length+nested;
  const field=row.fields.findIndex(f=>column<f.end);
  return field<0 ? row.fields.length-1 : field;
}
