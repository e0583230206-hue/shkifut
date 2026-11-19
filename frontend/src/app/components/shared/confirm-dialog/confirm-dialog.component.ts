import { Component, Input } from '@angular/core';
import { NbButtonModule, NbCardModule, NbDialogRef } from '@nebular/theme';

// A clear confirmation window (replaces the browser's plain confirm box). Closes with true only when the person confirms.
@Component({
  selector: 'app-confirm-dialog',
  imports: [NbCardModule, NbButtonModule],
  template: `
    <nb-card class="confirm-card" role="alertdialog" [attr.aria-label]="title">
      <nb-card-header>{{ title }}</nb-card-header>
      <nb-card-body>
        <p class="confirm-text">{{ message }}</p>
      </nb-card-body>
      <nb-card-footer class="confirm-actions">
        <button nbButton outline type="button" (click)="dialogRef.close(false)">{{ cancelText }}</button>
        <button nbButton [status]="danger ? 'danger' : 'primary'" type="button" (click)="dialogRef.close(true)" autofocus>{{ confirmText }}</button>
      </nb-card-footer>
    </nb-card>
  `,
  styles: [`
    :host { direction: rtl; display: block; }
    .confirm-card { min-width: min(92vw, 420px); border-radius: 14px; }
    .confirm-text { margin: 0; line-height: 1.6; }
    .confirm-actions { display: flex; justify-content: flex-start; gap: .6rem; flex-wrap: wrap; }
  `],
})
export class ConfirmDialogComponent {
  @Input() title = 'אישור פעולה';
  @Input() message = 'להמשיך?';
  @Input() confirmText = 'אישור';
  @Input() cancelText = 'ביטול';
  @Input() danger = false;

  constructor(public dialogRef: NbDialogRef<ConfirmDialogComponent>) { }
}
