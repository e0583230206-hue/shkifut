import { Component, OnInit, inject } from '@angular/core';
import { DatePipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { HttpClient } from '@angular/common/http';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { AuthService } from '../../services/auth.service';
import { WaitingService } from '../../services/waiting.service';
import type { KnownPerson } from '../admin/figure-review/figure-review.component';

/**
 * /known-people: the list of known people (KNOWN_PEOPLE). A person is added from the figure review ("+ הוסף לרשימה"); here the list is
 * read, renamed, switched between man and woman, or emptied. Turning a man into a woman, or removing a man, blurs at once every file
 * in which he was shown and checks it again (the server does it). The face prints stay on the server; no pictures are shown here.
 */
@Component({
  selector: 'app-known-people',
  imports: [RouterLink, DatePipe, FormsModule],
  template: `
<div class="kp-page" dir="rtl">
  <header class="kp-head">
    <a class="kp-back" routerLink="/review-queue">לעמוד הבדיקה</a>
    <h1>רשימת האנשים המוכרים</h1>
  </header>

  @if (!allowed) {
    <p class="kp-state">הדף הזה למאשרים בלבד.</p>
  } @else if (loading) {
    <p class="kp-state">טוען...</p>
  } @else {
    @if (!enabled) {
      <p class="kp-note warn">הרשימה עדיין כבויה באתר הזה: אפשר לבנות אותה, אבל הבדיקה האוטומטית לא משתמשת בה עד שתודלק.</p>
    }
    <p class="kp-note">
      <strong>גבר</strong> ברשימה מוצג בכל קובץ שבו המערכת מזהה אותו בוודאות. <strong>אישה</strong> ברשימה מטושטשת תמיד.
      כל מי שלא ברשימה, או שיש ספק לגביו, מטושטש. מוסיפים אנשים מתוך "בדיקת דמויות" של קובץ. כמה תמונות של אותו אדם עוזרות לזהות אותו.
    </p>
    <input class="kp-search" type="search" [(ngModel)]="query" placeholder="חיפוש לפי שם" aria-label="חיפוש לפי שם">
    <p class="kp-count">{{ men }} גברים · {{ women }} נשים</p>

    @if (!filtered.length) {
      <p class="kp-state">{{ people.length ? 'אין תוצאות לחיפוש.' : 'הרשימה ריקה.' }}</p>
    }
    <ul class="kp-list">
      @for (p of filtered; track p.id) {
      <li class="kp-item" [class.woman]="p.label === 'woman'">
        @if (editing === p.id) {
          <input class="kp-name-input" [(ngModel)]="editName" maxlength="80" aria-label="שם חדש" (keydown.enter)="saveName(p)">
          <button type="button" class="kp-btn primary" (click)="saveName(p)" [disabled]="busy">שמור</button>
          <button type="button" class="kp-btn" (click)="editing = ''">ביטול</button>
        } @else {
          <span class="kp-label">{{ p.label === 'man' ? 'גבר' : 'אישה' }}</span>
          <span class="kp-name">{{ p.name }}</span>
          <small class="kp-meta">{{ p.prints }} טביעות · נוסף {{ p.addedAt ? (p.addedAt | date:'d.M.yy') : '' }}{{ p.addedBy ? ' · ' + p.addedBy : '' }}</small>
          <span class="kp-actions">
            <button type="button" class="kp-btn" (click)="startEdit(p)">שינוי שם</button>
            <button type="button" class="kp-btn" (click)="switchLabel(p)" [disabled]="busy">{{ p.label === 'man' ? 'סמן כאישה' : 'סמן כגבר' }}</button>
            <button type="button" class="kp-btn danger" (click)="remove(p)" [disabled]="busy">הסר</button>
          </span>
        }
      </li>
      }
    </ul>
    @if (error) { <p class="kp-error" role="alert">{{ error }}</p> }
  }
</div>`,
  styles: [`
    .kp-page { max-width: 760px; margin: 0 auto; padding: 12px 16px 48px; color: var(--tc-text, #1b1f2a); }
    .kp-head { display: flex; align-items: center; gap: 12px; padding: 10px 0; }
    .kp-head h1 { flex: 1; margin: 0; font-size: 1.3rem; font-weight: 800; }
    .kp-back { color: var(--tc-link, #1d4ed8); text-decoration: underline; }
    .kp-note { padding: 8px 12px; border-radius: 10px; background: var(--tc-card, #fff); font-size: .92rem; }
    .kp-note.warn { background: #fff4d6; color: #6b4e00; }
    .kp-search { width: 100%; padding: 8px 10px; border: 1px solid #c3cad6; border-radius: 10px; font: inherit; }
    .kp-count { margin: 8px 0; color: #666; font-size: .9rem; }
    .kp-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
    .kp-item { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 12px; border-radius: 10px;
      background: var(--tc-card, #fff); border-inline-start: 4px solid #2e7d32; }
    .kp-item.woman { border-inline-start-color: #b42318; }
    .kp-label { font-weight: 700; min-width: 3em; }
    .kp-name { font-weight: 600; flex: 1; }
    .kp-meta { color: #666; width: 100%; }
    .kp-actions { display: flex; gap: 6px; flex-wrap: wrap; }
    .kp-btn { padding: 3px 10px; border: 1px solid #c3cad6; border-radius: 8px; background: transparent; font: inherit; cursor: pointer; }
    .kp-btn.primary { background: #1d4ed8; color: #fff; border-color: #1d4ed8; }
    .kp-btn.danger { color: #b42318; border-color: #b42318; }
    .kp-btn:disabled { opacity: .6; cursor: default; }
    .kp-name-input { flex: 1; padding: 4px 8px; border: 1px solid #c3cad6; border-radius: 8px; font: inherit; }
    .kp-state { padding: 16px 0; }
    .kp-error { color: #b42318; }
  `],
})
export class KnownPeopleComponent implements OnInit {
  private http = inject(HttpClient);
  private auth = inject(AuthService);

  allowed = true;
  loading = true;
  enabled = false;
  busy = false;
  error = '';
  people: KnownPerson[] = [];
  query = '';
  editing = '';
  editName = '';

  get filtered() {
    const q = this.query.trim();
    return q ? this.people.filter(p => p.name.includes(q)) : this.people;
  }
  get men() { return this.people.filter(p => p.label === 'man').length; }
  get women() { return this.people.filter(p => p.label === 'woman').length; }

  async ngOnInit() {
    const user = await this.auth.loadUserInfo().catch(() => undefined);
    if (!WaitingService.canSee(user)) {
      this.allowed = false;
      this.loading = false;
      return;
    }
    await this.load();
  }

  private async load() {
    try {
      const res = await firstValueFrom(this.http.get<{ enabled: boolean; people: KnownPerson[] }>('/api/admin/known-people'));
      this.enabled = res.enabled;
      this.people = res.people || [];
    } catch (e: any) {
      if (e?.status === 401) this.allowed = false;
      else this.error = 'שגיאה בטעינת הרשימה';
    } finally {
      this.loading = false;
    }
  }

  startEdit(p: KnownPerson) {
    this.editing = p.id;
    this.editName = p.name;
  }

  async saveName(p: KnownPerson) {
    if (!this.editName.trim() || this.busy) return;
    await this.patch(p, { name: this.editName });
    this.editing = '';
  }

  async switchLabel(p: KnownPerson) {
    const toWoman = p.label === 'man';
    const question = toWoman
      ? `לסמן את "${p.name}" כאישה?\nכל קובץ שבו הוצג יטושטש מיד וייבדק מחדש, ומעכשיו תטושטש תמיד.`
      : `לסמן את "${p.name}" כגבר?\nמעכשיו יוצג בכל קובץ חדש שבו יזוהה בוודאות. ודא שזה באמת גבר.`;
    if (!window.confirm(question)) return;
    await this.patch(p, { label: toWoman ? 'woman' : 'man' });
  }

  async remove(p: KnownPerson) {
    const question = p.label === 'man'
      ? `להסיר את "${p.name}" מהרשימה?\nכל קובץ שבו הוצג יטושטש מיד וייבדק מחדש.`
      : `להסיר את "${p.name}" מהרשימה?\nהיא תטושטש רק כשהבדיקה הרגילה תטשטש אותה.`;
    if (!window.confirm(question)) return;
    this.busy = true;
    this.error = '';
    try {
      await firstValueFrom(this.http.delete(`/api/admin/known-people/${p.id}`));
      this.people = this.people.filter(x => x.id !== p.id);
    } catch {
      this.error = 'ההסרה נכשלה';
    } finally {
      this.busy = false;
    }
  }

  private async patch(p: KnownPerson, body: { name?: string; label?: string }) {
    this.busy = true;
    this.error = '';
    try {
      const saved = await firstValueFrom(this.http.patch<KnownPerson>(`/api/admin/known-people/${p.id}`, body));
      Object.assign(p, saved);
    } catch {
      this.error = 'השמירה נכשלה';
    } finally {
      this.busy = false;
    }
  }
}
