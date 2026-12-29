import * as vscode from 'vscode';
import {spawn} from 'node:child_process';
import {randomBytes} from 'node:crypto';
import {constants} from 'node:fs';
import {copyFile,mkdtemp,open,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';

// Direct stdout to disk so the extension host never buffers the ACH file.
async function build(binary:string,plan:unknown,signal:AbortSignal,path:string){
  const out=await open(path,'wx',0o600);
  try{
    await new Promise<void>((resolve,reject)=>{
      const child=spawn(binary,['build','-'],{signal,stdio:['pipe',out.fd,'pipe']});
      let message='';
      child.stderr!.on('data',chunk=>{if(message.length<500)message+=chunk.toString().slice(0,500);});
      child.on('error',reject);
      child.on('close',code=>{
        if(code===0)resolve();
        else reject(Error(message.trim()||'Could not run the generator.'));
      });
      child.stdin!.on('error',reject);
      child.stdin!.end(JSON.stringify(plan));
    });
  }finally{
    await out.close();
  }
}

export function registerGenerator(context:vscode.ExtensionContext){
  let panel:vscode.WebviewPanel|undefined;
  context.subscriptions.push({dispose:()=>panel?.dispose()});
  return vscode.commands.registerCommand('nacha.generate',()=>{
    if(panel){panel.reveal();return;}
    const media=vscode.Uri.joinPath(context.extensionUri,'media');
    panel=vscode.window.createWebviewPanel('nacha.generator','Generate NACHA file',vscode.ViewColumn.Active,
      {enableScripts:true,retainContextWhenHidden:true,localResourceRoots:[media]});
    const view=panel.webview;
    const nonce=randomBytes(16).toString('hex');
    const asset=(name:string)=>view.asWebviewUri(vscode.Uri.joinPath(media,name));
    let busy=false;
    const controller=new AbortController();
    panel.onDidDispose(()=>{controller.abort();panel=undefined;});
    view.onDidReceiveMessage(async msg=>{
      if(busy||msg?.type!=='generate'||!msg.plan)return;
      busy=true;
      let saved=false;
      let temp:string|undefined;
      try{
        temp=await mkdtemp(join(tmpdir(),'nacha-'));
        const output=join(temp,'output.ach');
        await build(context.asAbsolutePath('bin/nacha'),msg.plan,controller.signal,output);
        if(controller.signal.aborted)return;
        const dir=vscode.workspace.workspaceFolders?.find(f=>f.uri.scheme==='file')?.uri;
        const file=await vscode.window.showSaveDialog({
          title:'Save validated NACHA test file',saveLabel:'Save and inspect',
          defaultUri:dir && vscode.Uri.joinPath(dir,'test-'+Date.now()+'.ach'),
          filters:{'NACHA file':['ach','nacha']}
        });
        if(!file || controller.signal.aborted)return;
        if(file.scheme!=='file')throw Error('Choose a local file.');
        await copyFile(output,file.fsPath,constants.COPYFILE_EXCL);
        saved=true;
        await vscode.commands.executeCommand('nacha.inspect',file);
      }catch(e){
        const message=saved?'File saved. Use NACHA: Inspect File to open it.':
          (e as NodeJS.ErrnoException).code==='EEXIST'?'File already exists. Choose a new name to keep the existing file.':(e as Error).message;
        if(!controller.signal.aborted)void view.postMessage({type:'error',message});
      }finally{
        if(temp)await rm(temp,{recursive:true,force:true}).catch(console.error);
        busy=false;
        if(!controller.signal.aborted)void view.postMessage({type:'done',saved});
      }
    });
    const reasons=encodeURIComponent(JSON.stringify(require('./codes.json')));
    view.html=`<!doctype html><html lang="en"><head><meta charset="utf-8">
      <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${view.cspSource}; script-src 'nonce-${nonce}'">
      <link rel="stylesheet" href="${asset('generator.css')}"></head>
      <body><main data-reasons="${reasons}"></main><script nonce="${nonce}" src="${asset('generator.js')}"></script></body></html>`;
  });
}
