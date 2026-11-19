import { Component, Input, OnInit } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { NbButtonModule, NbCardModule, NbInputModule, NbToastrService } from '@nebular/theme';
import { AdminService } from '../../../services/admin.service';
import { Reports, Report } from '../../../models/report.model';
import { MyMessagesService, ThreadMessage } from '../../../services/my-messages.service';
import { PrivateFile, fileEmbed } from '../../../services/private-file';
import { MessageTimePipe } from '../../../pipes/message-time.pipe';
import { ThreadTextComponent } from '../../shared/thread-text/thread-text.component';

type AdminThreadMessage = ThreadMessage & { by?: string };

@Component({
  selector: 'app-reports',
  imports: [NbCardModule, NbButtonModule, NbInputModule, FormsModule, MessageTimePipe, ThreadTextComponent],
  templateUrl: './reports.component.html',
  styleUrl: './reports.component.scss'
})
export class ReportsComponent implements OnInit {
  reports: Reports = [];
  @Input() status: 'open' | 'closed' | 'all' = 'open';

  threads: Record<number, AdminThreadMessage[] | undefined> = {};
  expanded: Record<number, boolean> = {};
  drafts: Record<number, string> = {};

  /** files attached to the reply being written, per report (uploaded as picked, sent as links with the reply) */
  files: Record<number, PrivateFile[]> = {};
  uploading = false;
  readonly maxFiles = 4;

  constructor(
    private adminService: AdminService,
    private toastrService: NbToastrService,
    private myMessages: MyMessagesService,
  ) { }

  async pickFile(report: Report, event: Event) {
    const input = event.target as HTMLInputElement;
    const picked = Array.from(input.files ?? []);
    input.value = '';
    for (const f of picked) {
      const current = this.files[report.id] || [];
      if (current.length >= this.maxFiles) {
        this.toastrService.warning('', `אפשר לצרף עד ${this.maxFiles} קבצים לתשובה`);
        break;
      }
      this.uploading = true;
      try {
        this.files[report.id] = [...(this.files[report.id] || []), await this.myMessages.uploadPrivateFile(f)];
      } catch {
        this.toastrService.danger('', `הקובץ "${f.name}" לא נשלח. ייתכן שסוגו לא נתמך`);
      } finally {
        this.uploading = false;
      }
    }
  }

  removeFile(report: Report, index: number) {
    this.files[report.id] = (this.files[report.id] || []).filter((_, i) => i !== index);
  }

  ngOnInit(): void {
    this.adminService.getReports(this.status).then(reports => {
      this.reports = reports;
    })
      .catch(() => this.toastrService.danger('', 'אירעה שגיאה בעת טעינת הדיווחים'));
  }

  toggleReport(report: Report) {
    report.closed = !report.closed;
    report.updatedAt = new Date();
    this.adminService.setReports(report).then(() => {
      this.toastrService.success('', report.closed ? 'דיווח נסגר בהצלחה' : 'דיווח נפתח מחדש');
      this.adminService.refreshInbox();
      this.status === 'all' ? this.reports[this.reports.findIndex(r => r.id === report.id)] = report : this.reports = this.reports.filter(r => r.id !== report.id);
    }).catch(() => {
      // the server did not save it: show the state it really has
      report.closed = !report.closed;
      this.toastrService.danger('', 'השינוי לא נשמר, נסו שוב');
    });
  }

  async toggleThread(report: Report) {
    this.expanded[report.id] = !this.expanded[report.id];
    if (this.expanded[report.id] && !this.threads[report.id]) {
      try {
        const res = await this.adminService.getThread('report', report.id);
        this.threads[report.id] = res.thread;
      } catch {
        this.toastrService.danger('', 'שגיאה בטעינת השיחה');
      }
    }
  }

  // the reply goes to the reporter's personal area (reporters are always logged in)
  async sendReply(report: Report) {
    const reply = [(this.drafts[report.id] || '').trim(), ...(this.files[report.id] || []).map(fileEmbed)].filter(Boolean).join('\n');
    if (!reply || this.uploading) return;
    try {
      await this.adminService.setReportReply(report.id, reply);
      this.drafts[report.id] = '';
      this.files[report.id] = [];
      this.threads[report.id] = [...(this.threads[report.id] || []), { from: 'admin', text: reply, at: new Date().toISOString() }];
      report.reply = reply;
      report.repliedAt = new Date().toISOString();
      this.toastrService.success('', 'התשובה נשמרה ותופיע אצל המדווח');
    } catch {
      this.toastrService.danger('', 'שגיאה בשמירת התשובה');
    }
  }

  viewReport(messageId: number) {
    window.open(`${window.location.origin}/#${messageId}`, '_blank');
  }
}
