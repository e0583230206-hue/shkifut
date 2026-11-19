import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { AuthService } from './auth.service';
import { PersonalService } from './personal.service';
import { NbToastrService } from '@nebular/theme';
import { SoundService } from './sound.service';
export interface StaffFile { id:string; name:string; mime:string; size:number; }
/** 👍 on a staff message: how many, whether I did, and who (public names) */
export interface StaffLikes { count:number; mine:boolean; names:string[]; }
export interface StaffQuote { id:number; name:string; text:string; }
export interface StaffPerson { email:string; name:string; me?:boolean; }
export interface StaffMessage { id:number; text:string; at:string; name:string; mine:boolean; files:StaffFile[]; likes?:StaffLikes; quote?:StaffQuote; mentions?:string[]; mentionsMe?:boolean; }
@Injectable({providedIn:'root'})
export class StaffChatService {
  enabled=false; open=false; unread=0; messages:StaffMessage[]=[]; error=''; loading=false;
  identity=''; private epoch=0; private refreshAgain=false; private previous?:number; private likesRev?:number; private mentionLast?:number; people:StaffPerson[]=[];
  constructor(private http:HttpClient, auth:AuthService, private personal:PersonalService, private toast:NbToastrService, private sound:SoundService) {
    auth.userChanges.subscribe(u=>{
      const enabled=!!u && ['admin','moderator','reviewer','writer'].some(p=>u.privileges?.[p]);
      const identity=enabled ? u!.id||u!.email : '';
      if(identity===this.identity)return;
      this.epoch++;this.identity=identity;this.enabled=enabled;this.open=false;this.unread=0;this.messages=[];this.previous=undefined;this.likesRev=undefined;this.mentionLast=undefined;this.people=[];this.error='';
      document.body.classList.remove('staff-chat-open');
      if(enabled)void this.refresh();
    });
    setInterval(()=>{if(!document.hidden)void this.refresh();},8000);
    window.addEventListener('focus',()=>void this.refresh());
  }
  toggle(){this.open=!this.open;document.body.classList.toggle('staff-chat-open',this.open);if(this.open)void this.refresh();}
  async refresh(){
    if(!this.enabled)return;if(this.loading){this.refreshAgain=true;return;}
    this.loading=true;const epoch=this.epoch;
    try {
      const s=await firstValueFrom(this.http.get<{unread:number;latest:number;likesRev?:number;mentionLast?:number}>('/api/staff/summary'));
      if(epoch!==this.epoch)return;
      if(this.previous!==undefined && s.latest>this.previous && s.unread>this.unread && !this.open && this.personal.ready && this.personal.preferences.chatToast)
        {if(!(s.mentionLast&&this.mentionLast!==undefined&&s.mentionLast>this.mentionLast)){this.toast.info('פתחו את צ׳אט הצוות לקריאה','הודעה חדשה בצוות',{duration:5000});this.sound.play('chat');}}
      // someone tagged me: its own popup and sound (also when the chat is open)
      if(this.mentionLast!==undefined && (s.mentionLast??0)>this.mentionLast && this.personal.ready && this.personal.preferences.chatToast){
        this.toast.warning('פתחו את צ׳אט הצוות כדי לראות','תייגו אותך בצ׳אט הצוות',{duration:7000});this.sound.play('mention');
      }
      this.mentionLast=s.mentionLast??0;
      this.previous=s.latest;this.unread=s.unread;
      if(this.open){
        const after=this.messages.at(-1)?.id;
        const list=await firstValueFrom(this.http.get<StaffMessage[]>('/api/staff/messages'+(after?'?after='+after:'')));
        if(epoch!==this.epoch)return;
        this.messages=after?[...this.messages,...list.filter(m=>!this.messages.some(x=>x.id===m.id))]:list;
        // someone liked or took a like back since the last look: the likes of the messages shown are asked for again
        if(after && this.likesRev!==undefined && s.likesRev!==this.likesRev)await this.refreshLikes(epoch);
      }
      this.likesRev=s.likesRev;
      this.error='';
    } catch(e:any){if(epoch===this.epoch){this.error='לא ניתן לעדכן את הצ׳אט. נסו שוב.';if(e.status===403||e.status===401){this.enabled=false;this.open=false;this.messages=[];this.unread=0;document.body.classList.remove('staff-chat-open');}}}
    finally{this.loading=false;if((epoch!==this.epoch||this.refreshAgain)&&this.enabled){this.refreshAgain=false;void this.refresh();}}
  }
  async older(){const first=this.messages[0]?.id;if(!first)return;const epoch=this.epoch;const list=await firstValueFrom(this.http.get<StaffMessage[]>('/api/staff/messages?before='+first));if(epoch===this.epoch)this.messages=[...list,...this.messages];return list.length;}
  async seen(id:number){if(!this.open||document.hidden)return;const epoch=this.epoch;await firstValueFrom(this.http.post('/api/staff/seen',{upTo:id}));if(epoch===this.epoch)await this.refresh();}
  async send(text:string,files:StaffFile[],replyTo=0,mentions:string[]=[]){const epoch=this.epoch;await firstValueFrom(this.http.post<StaffMessage>('/api/staff/messages',{text,files:files.map(f=>f.id),replyTo,mentions}));if(epoch===this.epoch)await this.refresh();}
  /** the staff names for @ (asked once per opening) */
  async loadPeople(){if(this.people.length)return;try{this.people=await firstValueFrom(this.http.get<StaffPerson[]>('/api/staff/people'));}catch{/* no list: @ still types text */}}
  private async refreshLikes(epoch:number){
    const ids=this.messages.slice(-200).map(m=>m.id);if(!ids.length)return;
    const r=await firstValueFrom(this.http.get<{likes:Record<string,StaffLikes>}>('/api/staff/likes?ids='+ids.join(',')));
    if(epoch!==this.epoch)return;
    for(const m of this.messages){const l=r.likes[String(m.id)];if(l)m.likes=l;}
  }
  /** 👍, or take it back. Shown at once; the server's answer (with the others' likes) replaces it. */
  async like(m:StaffMessage){
    const before=m.likes??{count:0,mine:false,names:[]};
    m.likes={...before,mine:!before.mine,count:before.count+(before.mine?-1:1)};
    try{m.likes=await firstValueFrom(this.http.post<StaffLikes>(`/api/staff/messages/${m.id}/like`,{}));}
    catch{m.likes=before;this.toast.danger('','הלייק לא נשמר, נסו שוב');}
  }
  upload(file:File){const data=new FormData();data.append('file',file);return firstValueFrom(this.http.post<StaffFile>('/api/staff/upload',data));}
}
