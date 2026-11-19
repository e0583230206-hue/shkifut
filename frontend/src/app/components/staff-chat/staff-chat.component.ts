import { Component, ElementRef, ViewChild, AfterViewChecked } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { DatePipe } from '@angular/common';
import { StaffChatService, StaffFile, StaffMessage, StaffPerson } from '../../services/staff-chat.service';
@Component({selector:'app-staff-chat',imports:[FormsModule,DatePipe],templateUrl:'./staff-chat.component.html',styleUrl:'./staff-chat.component.scss'})
export class StaffChatComponent implements AfterViewChecked {
  @ViewChild('history') history?:ElementRef<HTMLElement>;
  text='';files:StaffFile[]=[];busy=false;error='';olderAvailable=true;private bottom=true;private last=0;private seen=0;private wasOpen=false;private identity='';
  constructor(public chat:StaffChatService){}
  ngAfterViewChecked(){
    if(this.identity!==this.chat.identity){this.identity=this.chat.identity;this.text='';this.files=[];this.last=0;this.seen=0;this.error='';this.olderAvailable=true;}
    if(!this.chat.open){this.wasOpen=false;return;}
    if(!this.wasOpen){this.bottom=true;this.wasOpen=true;}
    const el=this.history?.nativeElement;if(!el)return;
    const last=this.chat.messages.at(-1)?.id||0;
    if(last!==this.last&&this.bottom){el.scrollTop=el.scrollHeight;this.last=last;}
    if(this.bottom&&last>this.seen&&!document.hidden){this.seen=last;void this.chat.seen(last).catch(()=>this.seen=0);}
  }
  scroll(){const el=this.history?.nativeElement;if(el)this.bottom=el.scrollHeight-el.scrollTop-el.clientHeight<70;}
  async older(){this.bottom=false;try{this.olderAvailable=!!(await this.chat.older());}catch{this.error='טעינת ההיסטוריה נכשלה';}}
  async attach(event:Event){const input=event.target as HTMLInputElement;const selected=Array.from(input.files||[]);input.value='';if(selected.length+this.files.length>4){this.error='אפשר לצרף עד ארבעה קבצים';return;}this.busy=true;this.error='';const identity=this.chat.identity;try{for(const f of selected){if(f.size>25*1024*1024)throw Error();const uploaded=await this.chat.upload(f);if(identity!==this.chat.identity)return;this.files.push(uploaded);}}catch{this.error='העלאת הקובץ נכשלה. הגודל המרבי הוא 25MB';}finally{this.busy=false;}}
  /** how a staff file is shown: a picture, a player, or a file card (decided by its type, then by its name) */
  /** "את, יצחק ומשה" / "יצחק" — who liked, short */
  likeNames(m:StaffMessage):string{
    const n=m.likes?.names??[];
    if(n.length<=3)return n.length>1?n.slice(0,-1).join(', ')+' ו'+n[n.length-1]:(n[0]??'');
    return n.slice(0,2).join(', ')+` ועוד ${n.length-2}`;
  }
  likeTitle(m:StaffMessage):string{
    const n=m.likes?.names??[];
    return (m.likes?.mine?'לחיצה מבטלת את הלייק שלך':'לייק')+(n.length?' · אהבו: '+n.join(', '):'');
  }
  likeLabel(m:StaffMessage):string{
    const c=m.likes?.count??0;
    return (m.likes?.mine?'ביטול לייק':'לייק')+(c?` (${c}: ${(m.likes?.names??[]).join(', ')})`:'');
  }
  kindOf(f:StaffFile):'image'|'video'|'audio'|'file'{
    const mime=(f.mime||'').toLowerCase();
    if(mime.startsWith('image/'))return 'image';
    if(mime.startsWith('video/'))return 'video';
    if(mime.startsWith('audio/')||mime==='application/ogg')return 'audio';
    if(mime)return 'file';
    const ext=(f.name.split('.').pop()||'').toLowerCase();
    if(['jpg','jpeg','png','gif','webp'].includes(ext))return 'image';
    if(['mp4','webm'].includes(ext))return 'video';
    if(['mp3','ogg','wav','m4a'].includes(ext))return 'audio';
    return 'file';
  }
  url(f:StaffFile){return '/api/staff/files/'+f.id;}
  async send(){if(this.busy||(!this.text.trim()&&!this.files.length))return;this.busy=true;this.error='';
    // tagged = the people picked from the @ list whose @name is still in the text
    const mentions=this.picked.filter(p=>this.text.includes('@'+p.name)).map(p=>p.email);
    try{await this.chat.send(this.text,this.files,this.replyTo?.id??0,mentions);this.text='';this.files=[];this.replyTo=null;this.picked=[];this.suggest=[];this.bottom=true;}catch{this.error='ההודעה לא נשלחה. התוכן נשמר כאן לניסיון נוסף.';}finally{this.busy=false;}}
  // ---- quote ----
  replyTo:StaffMessage|null=null;
  quote(m:StaffMessage){this.replyTo=m;setTimeout(()=>document.getElementById('staff-text')?.focus());}
  short(t:string){return t.length>60?t.slice(0,60)+'…':(t||'📎 קובץ');}
  jumpTo(id:number){const el=document.getElementById('staff-msg-'+id);if(!el)return;el.scrollIntoView({block:'center',behavior:'smooth'});el.classList.add('flash');setTimeout(()=>el.classList.remove('flash'),1600);}
  // ---- @ tags ----
  suggest:StaffPerson[]=[];private picked:StaffPerson[]=[];
  async typing(e:Event){const ta=e.target as HTMLTextAreaElement;const before=ta.value.slice(0,ta.selectionStart??ta.value.length);
    const m=/(^|\s)@([^\s@]{0,20})$/.exec(before);if(!m){this.suggest=[];return;}
    await this.chat.loadPeople();const q=m[2];this.suggest=this.chat.people.filter(p=>p.name.includes(q)&&!p.me).slice(0,6);}
  pick(p:StaffPerson){const ta=document.getElementById('staff-text') as HTMLTextAreaElement;const at=ta.selectionStart??this.text.length;const before=this.text.slice(0,at).replace(/@[^\s@]{0,20}$/,'@'+p.name+' ');
    this.text=before+this.text.slice(at);if(!this.picked.some(x=>x.email===p.email))this.picked.push(p);this.suggest=[];setTimeout(()=>{ta.focus();ta.selectionStart=ta.selectionEnd=before.length;});}
  /** the text with the tagged names marked */
  parts(m:StaffMessage):{t:string;tag:boolean}[]{const names=(m.mentions??[]).map(n=>'@'+n);if(!names.length)return[{t:m.text,tag:false}];
    const out:{t:string;tag:boolean}[]=[];let rest=m.text;
    while(rest){let at=-1,hit='';for(const n of names){const i=rest.indexOf(n);if(i>=0&&(at<0||i<at)){at=i;hit=n;}}
      if(at<0){out.push({t:rest,tag:false});break;}if(at>0)out.push({t:rest.slice(0,at),tag:false});out.push({t:hit,tag:true});rest=rest.slice(at+hit.length);}
    return out;}
}
