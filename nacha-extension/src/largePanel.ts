import {diagnose, Report, fieldIndex} from './engine';
import * as vscode from 'vscode';
import {basename} from 'node:path';
import {randomBytes} from 'node:crypto';
import {indexFile,Page,recordAt} from './large';
import {Source} from './source';

export async function openLarge(context:vscode.ExtensionContext,uri:vscode.Uri){
  if(uri.scheme!=='file')throw Error('Large file mode requires a local file.');
  const start=performance.now();
  const controller=new AbortController();
  const media=vscode.Uri.joinPath(context.extensionUri,'media');
  const sourceColumn=vscode.window.tabGroups.activeTabGroup.viewColumn;
  const panel=vscode.window.createWebviewPanel('nacha.large','NACHA · '+basename(uri.fsPath),
    {viewColumn:vscode.ViewColumn.Beside,preserveFocus:true},{enableScripts:true,localResourceRoots:[media],retainContextWhenHidden:true});
  context.subscriptions.push(panel);
  const view=panel.webview;
  const asset=(name:string)=>view.asWebviewUri(vscode.Uri.joinPath(media,name));
  const nonce=randomBytes(16).toString('hex');
  const index=indexFile(uri.fsPath,controller.signal);
  let generation=0,ready=false;
  let source:Source|undefined,cache:Page|undefined,timer:NodeJS.Timeout|undefined;
  let report:Report|undefined,checking=false,checkError='',last:object|undefined;
  const send=()=>{if(last && source && !controller.signal.aborted)void view.postMessage({...last,report,checking,checkError});};
  return new Promise((resolve,reject)=>{
    const fail=(e:Error)=>{
      if(!controller.signal.aborted)void view.postMessage({status:e.message});
      reject(e);
    };
    index.catch(fail);
    panel.onDidDispose(()=>{
      controller.abort();
      clearTimeout(timer);
      source?.dispose();
      void index.then(i=>i.close()).catch(()=>{});
      reject(Error('Panel closed.'));
    });
    function request(current:number,field?:number,column?:number,fieldName?:string,issueColumn?:number){
      const id=++generation;
      clearTimeout(timer);
      const latest=()=>!controller.signal.aborted && generation===id;
      async function show(){
        const file=await index;
        if(!latest() || !source)return;
        const page=cache && recordAt(cache,current) ? cache :
          await file.page(context.asAbsolutePath('bin/nacha'),current);
        if(!latest())return;
        cache=page;
        if(fieldName || issueColumn)field=fieldIndex(recordAt(page,current),fieldName,issueColumn);
        const selection=await source.sync(page,current,field,column,latest);
        if(latest() && selection){
          last={...page,...selection,current,generation:id,file:basename(uri.fsPath)};
          send();
        }
      }
      timer=setTimeout(()=>show().catch(e=>{if(latest())fail(e);}),column===undefined?0:24);
    }
    view.onDidReceiveMessage(async msg=>{
      if(msg?.type==='ready'&&!ready){
        ready=true;
        try{
          const file=await index;
          if(controller.signal.aborted)return;
          source=new Source(uri,file,nonce,sourceColumn,
            c=>request(c.current,undefined,c.column),()=>{
              generation++;
              cache=undefined;
              source?.dispose();
              source=undefined;
              fail(Error('Source edited. Save and reopen the inspector to refresh the disk index.'));
            });
          const cursor=source.cursor();
          request(cursor.current,undefined,cursor.column);
        }catch(e){fail(e as Error);}
        return;
      }
      if(msg?.generation!==generation)return;
      if(msg.type==='check' && source && !checking && !report){
        checking=true;
        checkError='';
        send();
        try{
          const file=await index;
          await file.checkVersion();
          const result=await diagnose(context.asAbsolutePath('bin/nacha'),uri.fsPath,controller.signal);
          await file.checkVersion();
          report=result;
        }catch(e){checkError=(e as Error).message;}
        finally{checking=false;send();}
        return;
      }
      if(msg.type==='go'&&Number.isInteger(msg.index)&&Number.isInteger(msg.field))request(msg.index,msg.field,undefined,msg.fieldName,msg.issueColumn);
      if(msg.type==='painted'){
        const elapsedMs=Math.round(performance.now()-start);
        const {count,summary}=await index;
        resolve({elapsedMs,records:count,entries:summary.entries,batches:summary.batches.length});
      }
    });
    view.html=`<!doctype html><html lang="en"><head><meta charset="utf-8">
      <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${view.cspSource}; script-src 'nonce-${nonce}'">
      <link rel="stylesheet" href="${asset('viewer.css')}"></head>
      <body><main id="app">Indexing records…</main><script nonce="${nonce}" src="${asset('viewer.js')}"></script></body></html>`;
  });
}
