import {registerGenerator} from './generator';
import {registerSource} from "./source";
import {openLarge} from './largePanel';
import * as vscode from 'vscode';
import { basename } from 'node:path';
import { randomBytes } from 'node:crypto';
import { bounds, Report, fieldIndex, inspect, locate, Row, summarize, group } from './engine';

export function activate(context: vscode.ExtensionContext) {
  const { window, workspace, Uri } = vscode;
  const binary = context.asAbsolutePath('bin/nacha');
  const media = Uri.joinPath(context.extensionUri, 'media');
  const highlight = window.createTextEditorDecorationType({
    backgroundColor: new vscode.ThemeColor('editor.findMatchHighlightBackground'),
    border: '1px solid', borderColor: new vscode.ThemeColor('focusBorder')
  });
  let panel: vscode.WebviewPanel | undefined;
  let editor: vscode.TextEditor | undefined;
  let rows: Row[] = [], ready = false;
  let report: Report | undefined;
  let current = 0, selected = 0, generation = 0;
  let cancel: AbortController | undefined, timer: NodeJS.Timeout | undefined;
  let status = '';
  let summary: object = {};
  function clear() {
    cancel?.abort();
    clearTimeout(timer);
    generation++;
    editor?.setDecorations(highlight, []);
    rows = [];
    report = undefined;
    current = selected = 0;
  }
  function render() {
    if (!ready || !panel || !editor) return;
    const row = rows[current];
    if (!row) {
      void panel.webview.postMessage({status: status || 'No records found.'});
      return;
    }
    void panel.webview.postMessage({
      generation, file: basename(editor.document.fileName), report, summary,
      current, selected, count: rows.length, ...group(rows,current)
    });
  }
  function show(index: number, field: number, navigate: boolean) {
    const row = rows[index];
    const f = row?.fields[field] ?? row?.details?.[field-row.fields.length];
    if (!editor || !row || !f) return;
    current = index;
    selected = field;
    const b = bounds(row, f);
    const range = new vscode.Range(b.line,b.start,b.line,b.end);
    editor.setDecorations(highlight,[range]);
    if (navigate) {
      editor.selection = new vscode.Selection(range.end,range.start);
      editor.revealRange(range, vscode.TextEditorRevealType.InCenterIfOutsideViewport);
    }
    render();
  }
  function follow() {
    if (!editor) return;
    const p = editor.selection.active;
    const hit = locate(rows,p.line,p.character);
    if (hit) show(hit.index,hit.field,false);
    else if (rows.length) show(current,selected,false);
    else render();
  }
  function refresh(delay = 0) {
    clear();
    const doc = editor?.document;
    if (!doc) return;
    status = 'Reading records…';
    render();
    if(doc.lineCount>85000 || doc.lineAt(0).text.length>8000000){
      status='Run NACHA: Open Large File to inspect the saved file.';render();return;
    }
    const id = generation;
    const controller = cancel = new AbortController();
    timer = setTimeout(async () => {
      try {
        const data = await inspect(binary,doc.getText(),controller.signal);
        if (id !== generation) return;
        const {records,...result}=data;
        rows = records ?? [];
        report = result;
        summary = summarize(rows);
        status = '';
        follow();
      } catch (error) {
        if (id !== generation) return;
        status = error instanceof Error ? error.message : 'Inspection failed.';
        render();
      }
    },delay);
  }
  function attach(source: vscode.TextEditor) {
    if (source === editor) { follow(); return; }
    clear();
    editor = source;
    refresh();
  }
  function open(source: vscode.TextEditor) {
    if (!panel) {
      panel = window.createWebviewPanel('nacha.inspector','NACHA Inspector',
        {viewColumn:vscode.ViewColumn.Beside,preserveFocus:true},
        {enableScripts:true,localResourceRoots:[media],retainContextWhenHidden:true});
      const view = panel.webview;
      const nonce = randomBytes(16).toString('hex');
      const asset = (name:string) => view.asWebviewUri(Uri.joinPath(media,name));
      panel.onDidDispose(() => { clear(); editor = panel = undefined; ready = false; });
      view.onDidReceiveMessage(msg => {
        if (msg?.type === 'ready') { ready=true; render(); return; }
        if (msg?.generation !== generation) return;
        if (msg.type === 'go' && Number.isInteger(msg.index) && Number.isInteger(msg.field)) {
          show(msg.index,msg.fieldName || msg.issueColumn ? fieldIndex(rows[msg.index],msg.fieldName,msg.issueColumn) : msg.field,true);
        }
      });
      view.html = `<!doctype html><html lang="en"><head><meta charset="utf-8">
        <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${view.cspSource}; script-src 'nonce-${nonce}'">
        <link rel="stylesheet" href="${asset('viewer.css')}"></head>
        <body><main id="app">Reading records…</main><script nonce="${nonce}" src="${asset('viewer.js')}"></script></body></html>`;
    } else panel.reveal(panel.viewColumn,true);
    attach(source);
  }
  context.subscriptions.push(registerGenerator(context),registerSource(),highlight,{ dispose: () => panel?.dispose() },
    vscode.commands.registerCommand('nacha.openLarge',async (uri?:vscode.Uri)=>{
      const file=uri ?? (await window.showOpenDialog({canSelectMany:false,openLabel:'Inspect ACH file'}))?.[0];
      if (file) return openLarge(context,file);
    }),
    vscode.commands.registerCommand('nacha.inspect',async (uri?:vscode.Uri) => {
      const tab=window.tabGroups.activeTabGroup.activeTab?.input;
      const target=uri??window.activeTextEditor?.document.uri??(tab instanceof vscode.TabInputText ? tab.uri : undefined);
      if(target?.scheme==='file' && (await workspace.fs.stat(target)).size>8*1024*1024)return openLarge(context,target);
      const source = uri ? await window.showTextDocument(uri) : window.activeTextEditor;
      if (source) open(source);
      else void window.showInformationMessage('Open an ACH file first.');
    }),
    window.onDidChangeActiveTextEditor(source => {
      if (panel?.visible && source?.document.languageId === 'nacha') attach(source);
    }),
    window.onDidChangeTextEditorSelection(e => { if (panel && e.textEditor === editor) follow(); }),
    workspace.onDidChangeTextDocument(e => {
      if (e.document === editor?.document && e.contentChanges.length) refresh(250);
    }),
    workspace.onDidCloseTextDocument(doc => { if (doc === editor?.document) panel?.dispose(); })
  );
}
