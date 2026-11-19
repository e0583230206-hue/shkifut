import { Component, OnInit } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { NbDialogRef, NbCardModule, NbButtonModule, NbInputModule, NbToastrService } from '@nebular/theme';
import { ChatService } from '../../../../../services/chat.service';
import { MyMessagesService } from '../../../../../services/my-messages.service';
import { PrivateFile } from '../../../../../services/private-file';

@Component({
  selector: 'app-report',
  imports: [
    NbCardModule,
    NbButtonModule,
    NbInputModule,
    FormsModule
  ],
  templateUrl: './report.component.html',
  styleUrl: './report.component.scss'
})
export class ReportComponent implements OnInit{
  messageId: number | undefined;
  reason: string = '';

  /** private files attached to the report (uploaded as picked, sent with the report) */
  files: PrivateFile[] = [];
  uploading = false;
  sending = false;
  readonly maxFiles = 4;

  constructor(
    public dialogRef: NbDialogRef<ReportComponent>,
    private chatService: ChatService,
    private toastrService: NbToastrService,
    private myMessages: MyMessagesService,
  ) { }

  ngOnInit() {
    this.messageId = this.dialogRef.componentRef.instance.messageId;
  }

  async pickFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const picked = Array.from(input.files ?? []);
    input.value = '';
    for (const f of picked) {
      if (this.files.length >= this.maxFiles) {
        this.toastrService.warning('', `אפשר לצרף עד ${this.maxFiles} קבצים לדיווח`);
        break;
      }
      this.uploading = true;
      try {
        this.files = [...this.files, await this.myMessages.uploadPrivateFile(f)];
      } catch {
        this.toastrService.danger('', `הקובץ "${f.name}" לא נשלח. ייתכן שסוגו לא נתמך`);
      } finally {
        this.uploading = false;
      }
    }
  }

  removeFile(index: number) {
    this.files = this.files.filter((_, i) => i !== index);
  }

  reportMessage() {
    if (!this.messageId || !this.reason.trim() || this.sending || this.uploading) {
      return;
    }
    this.sending = true;
    this.chatService.reportMessage(this.messageId, this.reason, this.files.map(f => f.id))
      .then(() => {
        this.toastrService.success('', 'הדיווח נשלח בהצלחה!');
        this.dialogRef.close();
      })
      .catch(() => this.toastrService.danger('', 'אירעה שגיאה בעת שליחת הדיווח, הדיווח לא נשלח'))
      .finally(() => this.sending = false);
  }
}
