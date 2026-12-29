// Local development-host benchmark. Start the stopwatch after VS Code startup.
const vscode=require('vscode');
const fs=require('node:fs');
const path=require('node:path');
const {performance}=require('node:perf_hooks');
exports.activate=async function(){
  const dir=path.resolve(__dirname,'..');
  const file=vscode.Uri.file(path.join(dir,'inbound-2m.ach'));
  const start=performance.now();
  const log=(event,data={})=>fs.appendFileSync(path.join(dir,'vscode-timing.jsonl'),JSON.stringify({
    time:new Date().toISOString(),ms:Math.round(performance.now()-start),event,...data
  })+'\n');
  log('start',{version:vscode.version,bytes:fs.statSync(file.fsPath).size});
  const listener=vscode.window.tabGroups.onDidChangeTabs(e=>{
    if(e.opened.some(t=>t.input?.uri?.fsPath===file.fsPath))log('tab opened');
  });
  try {
    const before=performance.now();
    await vscode.commands.executeCommand('vscode.open',file,{preview:false});
    const durationMs=Math.round(performance.now()-before);
    const tab=vscode.window.tabGroups.activeTabGroup.activeTab;
    log('vscode.open completed',{durationMs,tab:tab?.label,editorLines:vscode.window.activeTextEditor?.document.lineCount??null});
  } catch(e) { log('native error',{message:e.message}); }
  listener.dispose();
  if(vscode.extensions.getExtension('local-tools.nacha-inspector')){
    const before=performance.now();
    try{
      const result=await vscode.commands.executeCommand('nacha.openLarge',file);
      log('inspector rendered',{durationMs:Math.round(performance.now()-before),result});
    }catch(e){log('inspector error',{message:e.message});}
  }
};
