import { Component } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { NbButtonModule, NbCardModule, NbDialogRef, NbInputModule, NbToastrService } from '@nebular/theme';
import { ContactForm, ContactService } from '../../../services/contact.service';
import { AuthService } from '../../../services/auth.service';
import { MyMessagesService } from '../../../services/my-messages.service';
import { PrivateFile, fileEmbed } from '../../../services/private-file';

@Component({
  selector: 'app-contact',
  imports: [NbCardModule, NbButtonModule, NbInputModule, FormsModule],
  templateUrl: './contact.component.html',
  styleUrl: './contact.component.scss'
})
export class ContactComponent {
  form: ContactForm = { name: '', email: '', phone: '', subject: '', message: '', website: '', elapsedMs: 0 };
  sending = false;
  private readonly openedAt = Date.now();
  // must match contactMinFillMs in backend/contact.go
  private readonly minFillMs = 3000;

  loggedIn = false;

  constructor(
    public dialogRef: NbDialogRef<ContactComponent>,
    private contactService: ContactService,
    private toastrService: NbToastrService,
    private auth: AuthService,
    private myMessages: MyMessagesService,
  ) {
    // the reply comes back to the sender's personal area, so only logged-in people can send
    this.auth.loadUserInfo().then(u => this.loggedIn = !!u).catch(() => this.loggedIn = false);
  }

  get valid(): boolean {
    const f = this.form;
    return this.loggedIn && f.message.trim().length >= 5 && (f.email.trim().length > 0 || f.phone.trim().length > 0);
  }

  /** private files for the message (uploaded as picked; the reply and the inbox see them, nobody else) */
  pending: PrivateFile[] = [];
  uploading = false;
  readonly maxFiles = 4;

  async pickFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const picked = Array.from(input.files ?? []);
    input.value = '';
    for (const f of picked) {
      if (this.pending.length >= this.maxFiles) {
        this.toastrService.warning('', `אפשר לצרף עד ${this.maxFiles} קבצים לפנייה`);
        break;
      }
      this.uploading = true;
      try {
        this.pending = [...this.pending, await this.myMessages.uploadPrivateFile(f)];
      } catch {
        this.toastrService.danger('', `הקובץ "${f.name}" לא נשלח. ייתכן שסוגו לא נתמך`);
      } finally {
        this.uploading = false;
      }
    }
  }

  removePending(index: number) {
    this.pending = this.pending.filter((_, i) => i !== index);
  }

  async send() {
    if (!this.valid || this.sending || this.uploading) return;
    this.sending = true;
    try {
      // the server ignores a form sent within a few seconds of opening: a person who clicks at once waits here instead
      const waitMs = this.minFillMs - (Date.now() - this.openedAt);
      if (waitMs > 0) await new Promise(resolve => setTimeout(resolve, waitMs));
      const message = [this.form.message.trim(), ...this.pending.map(fileEmbed)].join('\n');
      await this.contactService.send({ ...this.form, message, elapsedMs: Date.now() - this.openedAt });
      return this.finish();
    } catch (err: any) {
      this.fail(err);
    } finally {
      this.sending = false;
    }
  }

  private async finish() {
    this.toastrService.success('', 'הפנייה נשלחה, תודה!');
    this.dialogRef.close();
  }

  private fail(err: any) {
    const msg = err?.status === 429 ? 'נשלחו יותר מדי פניות, נסו שוב מאוחר יותר'
      : err?.status === 425 ? 'הפנייה לא נשלחה. נסו שוב בעוד כמה שניות'
      : err?.status === 400 ? 'יש לבדוק את הפרטים בטופס'
      : 'שגיאה בשליחת הפנייה, הפנייה לא נשלחה';
    this.toastrService.danger('', msg);
  }

}
