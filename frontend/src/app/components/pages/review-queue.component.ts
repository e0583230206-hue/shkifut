import { Component, DestroyRef, ElementRef, HostListener, OnInit, ViewChild, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { DatePipe } from '@angular/common';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { NbLayoutModule } from '@nebular/theme';
import { AuthService } from '../../services/auth.service';
import { MediaModerationService } from '../../services/media-moderation.service';
import { WaitingItem, WaitingService } from '../../services/waiting.service';
import { ManualEditingService, ManualEditor, namesText } from '../../services/manual-editing.service';
import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { ChatMessage } from '../../services/chat.service';
import { MessageComponent } from '../channel/chat/message/message.component';

/**
 * /review-queue: everything that waits for a decision, one file at a time (opened in a new tab from the waiting bar).
 * The moderator moves between the files (arrows, the list, the keyboard, a swipe on a phone) and decides on each one with the same
 * bar as under a message (open, blur, manual blur, approve). The list holds no pictures: nothing is shown before it is chosen.
 * The chosen file is shown inside its whole message (text and all its files, as in the channel), so the reviewer understands what it is,
 * and everyone who may open this page may delete that message from here (the server checks the message still holds the file).
 */
@Component({
  selector: 'app-review-queue',
  // nb-layout: the dialogs of the moderator's bar (figure review, manual blur) open inside it
  imports: [NbLayoutModule, RouterLink, DatePipe, MessageComponent],
  templateUrl: './review-queue.component.html',
  styleUrl: './review-queue.component.scss',
})
export class ReviewQueueComponent implements OnInit {
  private auth = inject(AuthService);
  private moderation = inject(MediaModerationService);
  private waiting = inject(WaitingService);
  private destroyRef = inject(DestroyRef);
  /** ?id=<file>: open the page on that file (the links in the admin overview) */
  private startId = inject(ActivatedRoute).snapshot.queryParamMap.get('id') ?? '';
  private editing = inject(ManualEditingService);
  /** who is blurring which file now (a mark, see manual-editing.service.ts) */
  editingMap: Record<string, ManualEditor[]> = {};

  @ViewChild('host') host?: ElementRef<HTMLElement>;
  @ViewChild('stage') stage?: ElementRef<HTMLElement>;
  private http = inject(HttpClient);

  /** the message of the chosen file (null: none was found, then the file alone is shown as before) */
  message: ChatMessage | null = null;
  /** the file whose message was deleted here (a note instead of the message) */
  deletedFor = '';
  deleting = false;
  private showToken = 0;

  allowed = true;
  loading = true;
  /** the files in the order they came (the oldest first); a file that was decided stays in the list, marked, until the page is left */
  items: WaitingItem[] = [];
  done = new Set<string>();
  index = 0;
  private touchX = 0;
  private refreshSoon?: ReturnType<typeof setTimeout>;
  private refreshLate?: ReturnType<typeof setTimeout>;

  constructor() {
    this.destroyRef.onDestroy(() => { clearTimeout(this.refreshSoon); clearTimeout(this.refreshLate); });
  }

  get current(): WaitingItem | undefined { return this.items[this.index]; }
  get left(): number { return this.items.filter(i => !this.done.has(i.id)).length; }

  async ngOnInit() {
    const user = await this.auth.loadUserInfo().catch(() => undefined);
    if (!WaitingService.canSee(user)) {
      this.allowed = false;
      this.loading = false;
      return;
    }
    this.waiting.init(user);
    // the marks "X is blurring now": this page has no live stream, so it asks every 10 seconds
    this.editing.watch();
    this.editing.map$.pipe(takeUntilDestroyed(this.destroyRef)).subscribe(m => this.editingMap = m);
    const editTimer = setInterval(() => this.editing.changed(), 10_000);
    this.destroyRef.onDestroy(() => clearInterval(editTimer));
    this.waiting.summary$.pipe(takeUntilDestroyed(this.destroyRef)).subscribe(s => {
      if (!s) return;
      this.merge(s.items);
      if (this.loading) {
        this.loading = false;
        const at = this.items.findIndex(i => i.id === this.startId);
        if (at > 0) this.index = at;
        setTimeout(() => this.show());
      }
    });
  }

  /** New files join at the end; files that left the server's list were decided (here or by someone else). */
  private merge(fresh: WaitingItem[]) {
    const ids = new Set(fresh.map(i => i.id));
    for (const i of this.items) if (!ids.has(i.id)) this.done.add(i.id);
    for (const i of fresh) {
      if (!this.items.some(x => x.id === i.id)) this.items.push(i);
      this.done.delete(i.id);
    }
  }

  go(i: number) {
    if (i < 0 || i >= this.items.length || i === this.index) return;
    this.index = i;
    this.show();
    document.getElementById('rq-item-' + i)?.scrollIntoView({ block: 'nearest', inline: 'center' });
  }

  /** the next file that still waits (after the current one, then from the start) */
  nextWaiting() {
    const n = this.items.length;
    for (let k = 1; k <= n; k++) {
      const i = (this.index + k) % n;
      if (!this.done.has(this.items[i].id)) return this.go(i);
    }
  }

  /** Puts the chosen file in the page with the moderator's bar under it (the same code as in the channel). */
  private async show() {
    const el = this.host?.nativeElement;
    const item = this.current;
    if (!el) return;
    const token = ++this.showToken;
    el.replaceChildren();
    this.message = null;
    if (!item) return;
    this.listenForDecisions();
    // the whole message first; without one (not sent yet, or deleted) the file alone, as before
    const msg = await firstValueFrom(this.http.get<ChatMessage>(`/api/admin/review/file-message/${item.id}`)).catch(() => null);
    if (token !== this.showToken) return; // the reviewer already moved to another file
    if (msg?.id) {
      this.message = msg;
      return;
    }
    const media = document.createElement(item.kind === 'image' ? 'img' : 'video');
    media.setAttribute('src', `/api/files/${item.id}`);
    el.appendChild(media);
    await this.moderation.decorate(el, true);
  }

  /** A decision changes the bar; ask the server for the list again. The server keeps its count for 20 seconds, so ask once more after that.
   * (capture: the bar's buttons stop the click from going up; one listener for the life of the page, on the file and on the message) */
  private listenForDecisions() {
    const el = this.stage?.nativeElement;
    if (!el) return;
    if (!el.dataset['rqListen']) {
      el.dataset['rqListen'] = '1';
      el.addEventListener('click', e => {
        if (!(e.target instanceof Element) || !e.target.closest('button')) return;
        clearTimeout(this.refreshSoon);
        clearTimeout(this.refreshLate);
        this.refreshSoon = setTimeout(() => this.waiting.changed(), 1500);
        this.refreshLate = setTimeout(() => this.waiting.changed(), 22000);
      }, true);
    }
  }

  /** Deletes the whole message of the chosen file (after a question). */
  async deleteMessage() {
    const item = this.current;
    const msg = this.message;
    if (!item || !msg?.id || this.deleting) return;
    const files = new Set((msg.text ?? '').match(/\/api\/files\/[0-9a-f]{40}/g) ?? []).size;
    const what = files > 1 ? `ההודעה כולה תימחק מהערוץ, כולל הטקסט ו-${files} הקבצים שבה.` : 'ההודעה כולה תימחק מהערוץ, כולל הטקסט שבה.';
    if (!window.confirm(`למחוק את ההודעה?
${what}
אי אפשר לבטל את זה.`)) return;
    this.deleting = true;
    try {
      const res = await firstValueFrom(this.http.post<{ success?: boolean }>('/api/admin/review/delete-message', { fileId: item.id, messageId: msg.id }));
      if (!res?.success) throw new Error('not deleted');
      this.message = null;
      this.deletedFor = item.id;
      this.done.add(item.id);
      this.waiting.changed();
    } catch {
      window.alert('המחיקה נכשלה. נסו שוב בעוד רגע.');
    } finally {
      this.deleting = false;
    }
  }

  /** "יצחק" when someone else is blurring this file now, otherwise empty */
  editingBy(id: string): string {
    return namesText((this.editingMap[id] ?? []).filter(e => !e.me));
  }

  kindLabel(i: WaitingItem): string { return i.kind === 'video' ? 'סרטון' : 'תמונה'; }

  @HostListener('document:keydown', ['$event'])
  onKey(e: KeyboardEvent) {
    // not while typing, and not while a dialog of the bar (manual blur, figure review) is open
    const t = e.target;
    if (t instanceof Element && t.closest('input, textarea, select, [contenteditable], .cdk-overlay-container')) return;
    if (document.querySelector('.cdk-overlay-container nb-dialog-container')) return;
    // right to left: the right arrow is "back", the left arrow is "forward"
    if (e.key === 'ArrowLeft') { this.go(this.index + 1); e.preventDefault(); }
    if (e.key === 'ArrowRight') { this.go(this.index - 1); e.preventDefault(); }
  }

  touchStart(e: TouchEvent) { this.touchX = e.touches[0]?.clientX ?? 0; }
  touchEnd(e: TouchEvent) {
    const dx = (e.changedTouches[0]?.clientX ?? 0) - this.touchX;
    if (Math.abs(dx) < 60) return;
    // right to left: the next file is on the left, so a swipe to the right brings it in
    this.go(dx > 0 ? this.index + 1 : this.index - 1);
  }
}
