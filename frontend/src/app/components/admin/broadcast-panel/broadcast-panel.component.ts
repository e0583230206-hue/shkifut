import { Component } from '@angular/core';
import { NbButtonModule, NbCardModule, NbDialogService } from '@nebular/theme';
import { BroadcastDialogComponent } from '../../broadcast-dialog/broadcast-dialog.component';

// Admin area: "הודעה לכל המשתמשים". The writing and sending happen in the same dialog as before (its logic is unchanged);
// this screen only gives it a clear place in the management tools and says what happens when it is sent.
@Component({
  selector: 'app-broadcast-panel',
  imports: [NbCardModule, NbButtonModule],
  template: `
    <header class="panel-head">
      <h2>הודעה לכל המשתמשים</h2>
      <p class="intro">הודעה שתופיע ב"הודעות מהערוץ" של כל מי שהתחבר לאתר, עם מונה של הודעות שלא נקראו.
        אפשר לצרף עד 4 קבצים: תמונות, סרטונים או PDF.</p>
    </header>

    <nb-card class="panel-card">
      <nb-card-body>
        <ul class="facts">
          <li>ההודעה נשלחת מיד אחרי האישור, ואי אפשר לשנות אותה אחרי השליחה.</li>
          <li>קבצים שמצורפים כאן עוברים את אותה בדיקה כמו כל מדיה בערוץ.</li>
          <li>רק מנהל הערוץ יכול לשלוח הודעה כזו.</li>
        </ul>
        <button nbButton status="primary" class="compose-btn" (click)="compose()">כתיבת הודעה לכולם</button>
      </nb-card-body>
    </nb-card>
  `,
  styles: [`
    :host { display: block; direction: rtl; }
    .panel-head h2 { margin: 0 0 .3rem; font-size: 1.35rem; }
    .intro { margin: 0 0 1.1rem; color: var(--tc-muted, #68768a); line-height: 1.6; max-width: 46rem; }
    .panel-card { border-radius: 14px; box-shadow: 0 4px 16px #22334408; }
    .facts { margin: 0 0 1.2rem; padding-inline-start: 1.2rem; line-height: 1.8; }
    .compose-btn { border-radius: 999px; min-width: 14rem; }
  `],
})
export class BroadcastPanelComponent {
  constructor(private dialogs: NbDialogService) { }

  compose() {
    this.dialogs.open(BroadcastDialogComponent, { closeOnBackdropClick: false });
  }
}
