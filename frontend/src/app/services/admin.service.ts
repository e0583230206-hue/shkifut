import { HttpClient } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { BehaviorSubject, firstValueFrom, Observable, Subject } from 'rxjs';
import { ChatFile, ChatMessage } from './chat.service';
import { ResponseResult } from '../models/response-result.model';
import { Setting } from '../models/setting.model';
import { Reports, Report } from '../models/report.model';
import { Statistics } from '../models/statistics.model';
import { ThreadMessage } from './my-messages.service';

export interface PrivilegeUser {
  id?: string;
  username: string;
  email: string;
  publicName: string;
  privileges: Record<string, boolean>;
}

export type EditMsg = {
  new?: boolean;
  isScheduling?: boolean;
  message: ChatMessage;
}

@Injectable({
  providedIn: 'root'
})
export class AdminService {
  private messageEdit = new BehaviorSubject<EditMsg | undefined>(undefined);
  messageEditObservable = this.messageEdit.asObservable();

  private schedulingBus = new Subject<void>();
  schedulingBusObservable = this.schedulingBus.asObservable();

  private schedulingMessages: ChatMessage[] | null = null;

  /** Open (not handled) reports and contact messages, for the numbers next to the admin tabs; only the owner and "מנהל 1" can read them. */
  private inbox = new BehaviorSubject<{ reports: number; contact: number }>({ reports: 0, contact: 0 });
  inboxObservable = this.inbox.asObservable();
  private inboxEpoch=0;
  private inboxTimer?: ReturnType<typeof setInterval>;

  constructor(
    private http: HttpClient,
  ) { }

  async refreshInbox() {
    const epoch=this.inboxEpoch;
    try {
      const c = await firstValueFrom(this.http.get<{ reports: number; contact: number }>('/api/admin/inbox-counts'));
      if(epoch!==this.inboxEpoch)return;
      this.inbox.next({ reports: c.reports || 0, contact: c.contact || 0 });
    } catch { /* not allowed or offline: keep the last numbers */ }
  }

  /** Checks the numbers now and then once a minute (not while the tab is hidden). */
  startInboxWatch() {
    if (this.inboxTimer) return;
    this.refreshInbox();
    this.inboxTimer = setInterval(() => { if (!document.hidden) this.refreshInbox(); }, 60000);
  }

  stopInboxWatch() {
    this.inboxEpoch++;
    clearInterval(this.inboxTimer);
    this.inboxTimer = undefined;
    this.inbox.next({ reports: 0, contact: 0 });
  }

  reloadSchedulingMessage() {
    this.schedulingBus.next();
  }

  setEditMessage(edit: EditMsg | undefined) {
    this.messageEdit.next(edit);
  }

  getEditMessage(): EditMsg | undefined {
    return this.messageEdit.value;
  }

  getStatistics(): Promise<Statistics> {
    return firstValueFrom(this.http.get<Statistics>('/api/admin/statistics'));
  }

  resetPeakStatistics(): Promise<ResponseResult> {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/statistics/reset', {}));
  }

  addMessage(message: ChatMessage): Observable<ChatMessage> {
    return this.http.post<ChatMessage>('/api/admin/new', message);
  }

  editMessage(message: ChatMessage): Observable<ChatMessage> {
    return this.http.post<ChatMessage>(`/api/admin/edit-message`, message);
  }

  deleteMessage(id: number | undefined): Observable<ChatMessage> {
    return this.http.get<ChatMessage>(`/api/admin/delete-message/${id}`);
  }

  uploadFile(formData: FormData) {
    return this.http.post<ChatFile>('/api/admin/upload', formData, {
      reportProgress: true,
      observe: 'events',
      responseType: 'json'
    });
  }

  getPrivilegeUsersList(): Promise<PrivilegeUser[]> {
    return firstValueFrom(this.http.get<PrivilegeUser[]>('/api/admin/privilegs-users/get-list'));
  }

  setPrivilegeUsers(privilegeUsers: PrivilegeUser[]): Promise<ResponseResult> {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/privilegs-users/set', { list: privilegeUsers }));
  }

  setEmojis(emojis: string[] | undefined) {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/set-emojis', { emojis }));
  }

  getSettings(): Promise<Setting[]> {
    return firstValueFrom(this.http.get<Setting[]>('/api/admin/settings/get'));
  }

  setSettings(settings: Setting[]): Promise<ResponseResult> {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/settings/set', settings));
  }

  getReports(status: string): Promise<Reports> {
    return firstValueFrom(this.http.get<Reports>('/api/admin/reports/get', {
      params: {
        status: status
      }
    }));
  }

  setReports(report: Report): Promise<ResponseResult> {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/reports/set', report));
  }

  setReportReply(id: number, reply: string): Promise<ResponseResult> {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/reports/reply', { id, reply }));
  }

  // The whole conversation of a report or contact message (the moderators' names are included here).
  getThread(kind: 'report' | 'contact', id: number): Promise<{ thread: (ThreadMessage & { by?: string })[] }> {
    return firstValueFrom(this.http.get<{ thread: (ThreadMessage & { by?: string })[] }>('/api/admin/thread', { params: { kind, id } }));
  }

  // A general message to every user (the owner only).
  sendBroadcast(title: string, text: string, files: string[] = []): Promise<ResponseResult> {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/broadcast', { title, text, files }));
  }

  async getScheduledMessages(reload?: boolean): Promise<ChatMessage[]> {
    if (this.schedulingMessages && !reload) {
      return this.schedulingMessages;
    }

    try {
      this.schedulingMessages = await firstValueFrom(this.http.get<ChatMessage[]>('/api/admin/scheduled-messages/get'));
      return this.schedulingMessages;
    } catch {
      return this.schedulingMessages || [];
    }
  }

  setScheduledMessage(message: ChatMessage): Promise<ResponseResult> {
    this.schedulingMessages?.unshift(message);
    return this.updateSchedulingMessages();
  }

  editScheduledMessage(message: ChatMessage): Promise<ResponseResult> {
    if (message.id === undefined || !this.schedulingMessages) return Promise.reject('Message ID is undefined');
    this.schedulingMessages[message.id] = message;
    return this.updateSchedulingMessages();
  }

  deleteScheduledMessage(id: number | undefined): Promise<ResponseResult> {
    if (id === undefined || !this.schedulingMessages) return Promise.reject('Message ID is undefined');
    this.schedulingMessages.splice(id, 1);
    return this.updateSchedulingMessages();
  }

  private updateSchedulingMessages(): Promise<ResponseResult> {
    return firstValueFrom(this.http.post<ResponseResult>('/api/admin/scheduled-messages/update', this.schedulingMessages));
  }
}
