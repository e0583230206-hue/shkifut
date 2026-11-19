import { Component, Input } from '@angular/core';
import { ThreadPart, threadParts } from '../../../services/private-file';

// Shows one message of a personal conversation: its text, and any private file as a picture, a player or a file card.
// Text is always shown as text (no HTML from the message is ever rendered).
@Component({
  selector: 'app-thread-text',
  template: `
    @for (p of parts; track $index) {
      @if (p.kind === 'text') {
        <div class="tt-text">{{ p.text }}</div>
      } @else if (p.kind === 'image') {
        <a class="tt-media" [href]="p.url" target="_blank" rel="noopener"><img [src]="p.url" alt="תמונה מצורפת" loading="lazy"></a>
      } @else if (p.kind === 'video') {
        <video class="tt-media" [src]="p.url" controls preload="metadata" aria-label="סרטון מצורף"></video>
      } @else if (p.kind === 'audio') {
        <audio class="tt-audio" [src]="p.url" controls preload="metadata" aria-label="קובץ שמע מצורף"></audio>
      } @else {
        <a class="tt-file" [href]="p.url" target="_blank" rel="noopener">
          <span class="tt-file-icon" aria-hidden="true">📎</span>
          <span class="tt-file-name">{{ p.name }}</span>
          <span class="tt-file-open">פתיחה</span>
        </a>
      }
    }
  `,
  styles: [`
    :host { display: flex; flex-direction: column; gap: .5rem; }
    .tt-text { white-space: pre-wrap; line-height: 1.6; overflow-wrap: anywhere; }
    .tt-media { display: block; max-width: 100%; border-radius: 10px; overflow: hidden; }
    .tt-media img, .tt-media video { display: block; max-width: 100%; max-height: 360px; width: auto; height: auto; border-radius: 10px; }
    .tt-audio { width: min(100%, 320px); }
    .tt-file {
      display: flex; align-items: center; gap: .6rem; max-width: 100%;
      padding: .6rem .8rem; border: 1px solid var(--tc-border, #d8dee9); border-radius: 12px;
      background: var(--tc-surface, #fff); color: inherit; text-decoration: none;
    }
    .tt-file:hover, .tt-file:focus-visible { border-color: #aa3046; }
    .tt-file-icon { font-size: 1.3rem; flex: 0 0 auto; }
    .tt-file-name { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; font-weight: 600; }
    .tt-file-open { flex: 0 0 auto; font-size: .85rem; color: #aa3046; text-decoration: underline; }
  `],
})
export class ThreadTextComponent {
  parts: ThreadPart[] = [];

  @Input() set text(value: string | null | undefined) {
    this.parts = threadParts(value ?? '');
  }
}
