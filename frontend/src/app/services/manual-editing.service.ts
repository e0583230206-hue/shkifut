import { HttpClient } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { BehaviorSubject, firstValueFrom } from 'rxjs';

/** Somebody who has the manual blur tool of a file open right now. */
export interface ManualEditor {
  name: string;
  since: string;
  me?: boolean;
}

/** One open tool: says "I am here" every few seconds, and "I left" when it is closed. */
export interface ManualEditingSession {
  /** the other people in the same file (a warning, nobody is blocked) */
  readonly others$: BehaviorSubject<ManualEditor[]>;
  close(): void;
}

const HEARTBEAT_MS = 10_000;  // the server drops a mark after 30 seconds without a sign of life
const POLL_MS = 15_000;       // while someone is blurring something, ask again now and then (a mark can also expire quietly)

/**
 * "Who is blurring this file now" (backend/manual_editing.go): a mark, not a lock. The tools say when they open and close;
 * the bar under the media and the review queue show the mark. The live stream says when it changed ('manual-editing').
 */
@Injectable({ providedIn: 'root' })
export class ManualEditingService {
  private readonly _map = new BehaviorSubject<Record<string, ManualEditor[]>>({});
  readonly map$ = this._map.asObservable();
  private debounce?: ReturnType<typeof setTimeout>;
  private poll?: ReturnType<typeof setInterval>;
  private started = false;

  constructor(private http: HttpClient) { }

  /** Start following the marks (for moderators; the server answers 401/404 to anybody else and then nothing more happens). */
  watch() {
    if (this.started) return;
    this.started = true;
    void this.load();
  }

  /** The live stream said that a mark changed. */
  changed() {
    if (!this.started) return;
    clearTimeout(this.debounce);
    this.debounce = setTimeout(() => this.load(), 400);
  }

  /** The other people in this file now (not me). */
  othersIn(fileId: string): ManualEditor[] {
    return (this._map.value[fileId] ?? []).filter(e => !e.me);
  }

  private async load() {
    try {
      const m = await firstValueFrom(this.http.get<Record<string, ManualEditor[]>>('/api/admin/manual-editing'));
      this._map.next(m ?? {});
      const busy = Object.keys(m ?? {}).length > 0;
      if (busy && !this.poll) this.poll = setInterval(() => this.load(), POLL_MS);
      if (!busy && this.poll) { clearInterval(this.poll); this.poll = undefined; }
    } catch (e: any) {
      if (e?.status === 401 || e?.status === 403 || e?.status === 404) {   // not a moderator, or the tool is off
        this.started = false;
        clearInterval(this.poll);
        this.poll = undefined;
      }
    }
  }

  /** The tool of this file was opened. */
  open(fileId: string): ManualEditingSession {
    const url = `/api/admin/files/${fileId}/manual-blur/editing`;
    const others$ = new BehaviorSubject<ManualEditor[]>([]);
    let closed = false;
    const beat = async () => {
      if (closed) return;
      try {
        const r = await firstValueFrom(this.http.post<{ others: ManualEditor[] }>(url, {}));
        if (!closed) others$.next(r?.others ?? []);
      } catch { /* the next beat tries again */ }
    };
    void beat();
    const timer = setInterval(beat, HEARTBEAT_MS);
    // closing the tab or the browser: say "I left" on the way out (keepalive lets the request finish after the page is gone)
    const leave = () => {
      if (closed) return;
      closed = true;
      clearInterval(timer);
      window.removeEventListener('pagehide', leave);
      try { void fetch(url, { method: 'DELETE', keepalive: true, credentials: 'same-origin' }); } catch { /* the mark expires by itself */ }
      this.changed();
    };
    window.addEventListener('pagehide', leave);
    return { others$, close: leave };
  }
}

/** "יצחק" / "יצחק ומשה" / "יצחק, משה ושרה" */
export function namesText(eds: ManualEditor[]): string {
  const n = eds.map(e => e.name || 'איש צוות');
  if (n.length <= 1) return n[0] ?? '';
  return n.slice(0, -1).join(', ') + ' ו' + n[n.length - 1];
}

/** 14:35, or 19.11 14:35 when it is not today */
export function shortTime(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (isNaN(d.getTime())) return '';
  const hm = d.toLocaleTimeString('he-IL', { hour: '2-digit', minute: '2-digit' });
  return d.toDateString() === new Date().toDateString() ? hm : `${d.getDate()}.${d.getMonth() + 1} ${hm}`;
}
