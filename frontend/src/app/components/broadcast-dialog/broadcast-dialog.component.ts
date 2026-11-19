import { Component } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { HttpEventType } from '@angular/common/http';
import { NbButtonModule, NbCardModule, NbDialogRef, NbInputModule, NbToastrService } from '@nebular/theme';
import { AdminService } from '../../services/admin.service';

// The owner writes a general message: every user who logs in sees it in "הודעות מהערוץ" and gets a counter.
// Files are uploaded through the same upload as the messages; the server reads each file's name and kind itself.
@Component({
  selector: 'app-broadcast-dialog',
  imports: [NbCardModule, NbButtonModule, NbInputModule, FormsModule],
  templateUrl: './broadcast-dialog.component.html',
})
export class BroadcastDialogComponent {
  readonly maxFiles = 4;
  title = '';
  text = '';
  sending = false;
  uploading = false;
  uploadProgress = 0;
  files: { id: string; name: string }[] = [];

  constructor(
    public dialogRef: NbDialogRef<BroadcastDialogComponent>,
    private adminService: AdminService,
    private toastrService: NbToastrService,
  ) { }

  get valid(): boolean {
    return this.title.trim().length >= 1 && this.title.trim().length <= 100
      && this.text.trim().length >= 1 && this.text.trim().length <= 2000;
  }

  // Every picked file is kept (up to maxFiles, the rest are reported) and uploaded one after the other.
  private queue: File[] = [];

  onPick(event: Event) {
    const input = event.target as HTMLInputElement;
    const picked = Array.from(input.files ?? []);
    input.value = ''; // the same file can be picked again later
    const room = this.maxFiles - this.files.length - this.queue.length;
    if (picked.length > room) this.toastrService.warning('', `אפשר לצרף עד ${this.maxFiles} קבצים`);
    this.queue.push(...picked.slice(0, Math.max(0, room)));
    this.uploadNext();
  }

  private uploadNext() {
    if (this.uploading || !this.queue.length) return;
    const file = this.queue.shift()!;
    const formData = new FormData();
    formData.append('file', file);
    this.uploading = true;
    this.uploadProgress = 0;
    this.adminService.uploadFile(formData).subscribe({
      next: (event) => {
        if (event.type === HttpEventType.UploadProgress) {
          this.uploadProgress = Math.round((event.loaded / (event.total || 1)) * 100);
        } else if (event.type === HttpEventType.Response) {
          // the url is /api/files/<40 hex>.<ext>...: the id is the 40 hex characters
          const id = /\/api\/files\/([0-9a-f]{40})/.exec(event.body?.url ?? '')?.[1];
          if (id) this.files = [...this.files, { id, name: event.body?.filename || file.name }];
          else this.toastrService.danger('', 'הקובץ לא נקלט, נסו שוב');
          this.uploading = false;
          this.uploadNext();
        }
      },
      error: () => {
        this.uploading = false;
        this.queue = []; // a failed upload stops the rest of this pick
        this.toastrService.danger('', 'העלאת הקובץ נכשלה');
      },
    });
  }

  removeFile(index: number) {
    this.files = this.files.filter((_, i) => i !== index);
  }

  async send() {
    if (!this.valid || this.sending || this.uploading) return;
    this.sending = true;
    try {
      await this.adminService.sendBroadcast(this.title.trim(), this.text.trim(), this.files.map(f => f.id));
      this.toastrService.success('', 'ההודעה נשלחה לכל המשתמשים');
      this.dialogRef.close(true);
    } catch {
      this.toastrService.danger('', 'שגיאה בשליחת ההודעה');
    } finally {
      this.sending = false;
    }
  }
}
