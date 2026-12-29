import * as vscode from 'vscode';
import {basename} from 'node:path';
import {fieldAt,Index,Page,recordAt,sourceWindow} from './large';

type Cursor={current:number;column:number};

// Only serve in-memory registrations. A URI from a workspace cannot request disk reads.
const documents=new Map<string,()=>Promise<string>>();
export function registerSource(){
  return vscode.workspace.registerTextDocumentContentProvider('nacha-source',{
    provideTextDocumentContent(uri){return documents.get(uri.toString())?.();}
  });
}

export class Source implements vscode.Disposable {
  private readonly decoration=vscode.window.createTextEditorDecorationType({
    backgroundColor:new vscode.ThemeColor('editor.findMatchHighlightBackground'),
    border:'1px solid',borderColor:new vscode.ThemeColor('focusBorder')
  });
  private readonly listeners:vscode.Disposable[]=[];
  private readonly keys=new Set<string>();
  private editor?:vscode.TextEditor;
  private expected?:vscode.Selection;
  private disposed=false;
  private first=0;
  private last=-1;
  private virtual=false;

  constructor(private file:vscode.Uri,private index:Index,private session:string,
    private viewColumn:vscode.ViewColumn, follow:(c:Cursor)=>void, dirty:()=>void){
    this.editor=this.nativeEditor();
    if(this.editor)this.last=index.count-1;
    this.listeners.push(vscode.window.onDidChangeTextEditorSelection(e=>{
      if(this.disposed || e.textEditor!==this.editor)return;
      const selection=e.selections[0];
      if(!selection)return;
      const ignore=this.expected?.isEqual(selection);
      this.expected=undefined;
      if(!ignore && !this.editor.document.isDirty)follow(this.cursor());
    }),vscode.workspace.onDidChangeTextDocument(e=>{
      if(e.document.uri.toString()===this.file.toString() && e.contentChanges.length)dirty();
    }));
  }

  private nativeEditor(){
    return vscode.window.visibleTextEditors.find(e=>e.document.uri.toString()===this.file.toString() &&
      !e.document.isDirty && (this.index.stride===94 || e.document.lineCount>=this.index.count));
  }
  cursor():Cursor{
    const pos=this.editor?.selection.active;
    if(!pos)return {current:0,column:0};
    if(!this.virtual && this.index.stride===94){
      const current=Math.min(this.index.count-1,Math.floor(pos.character/94));
      return {current,column:pos.character-current*94};
    }
    return {current:Math.min(this.index.count-1,this.first+pos.line),column:pos.character};
  }

  async sync(page:Page,current:number,field:number|undefined,column:number|undefined,latest:()=>boolean){
    const row=recordAt(page,current)!;
    const selected=field??fieldAt(row,column??0);
    const f=row.fields[selected]??row.details?.[selected-row.fields.length];
    if(!f)return;
    const visible=this.editor && vscode.window.visibleTextEditors.includes(this.editor);
    const boundary=this.virtual && column!==undefined &&
      ((current===this.last && current<this.index.count-1)||(current===this.first && current>0));
    const move=!visible || boundary || current<this.first || current>this.last;
    if(move){
      const native=this.nativeEditor();
      if(native){
        this.editor=native;
        this.virtual=false;
        this.first=0;
        this.last=this.index.count-1;
      }else{
        const {first,last}=sourceWindow(current,this.index.count);
        const uri=vscode.Uri.from({scheme:'nacha-source',path:'/'+basename(this.file.fsPath)+' · '+(first+1)+'–'+(last+1),query:this.session});
        const key=uri.toString();
        documents.set(key,()=>this.index.source(first,last));
        this.keys.add(key);
        const document=await vscode.workspace.openTextDocument(uri);
        if(!latest() || this.disposed)return;
        const editor=await vscode.window.showTextDocument(document,{viewColumn:this.viewColumn,preserveFocus:field!==undefined,preview:true});
        if(!latest() || this.disposed)return;
        this.editor=editor;
        this.virtual=true;
        this.first=first;
        this.last=last;
      }
    }
    const editor=this.editor!;
    const packed=!this.virtual && this.index.stride===94;
    const line=packed?0:current-this.first;
    const base=packed?94*current:0;
    const range=new vscode.Range(line,base+f.start-1,line,base+f.end);
    editor.setDecorations(this.decoration,[range]);
    if(field!==undefined || move){
      const pos=new vscode.Position(line,base+(column??f.start-1));
      const selection=field===undefined?new vscode.Selection(pos,pos):new vscode.Selection(range.end,range.start);
      if(!editor.selection.isEqual(selection)){
        this.expected=selection;
        editor.selection=selection;
      }
      editor.revealRange(range,vscode.TextEditorRevealType.InCenterIfOutsideViewport);
    }
    return {selected,sourceRange:this.virtual?[this.first+1,this.last+1]:undefined};
  }
  dispose(){
    this.disposed=true;
    this.listeners.forEach(l=>l.dispose());
    this.decoration.dispose();
    for(const key of this.keys)documents.delete(key);
  }
}
