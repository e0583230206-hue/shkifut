import { Component, OnInit } from '@angular/core';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { FormsModule } from '@angular/forms';
import { NbButtonModule, NbCardModule, NbDialogRef, NbToastrService } from '@nebular/theme';

interface HoldState {
  held: boolean;
  approvedBy?: string;
  approvedAt?: string;
  viewed?: boolean;
  pending?: boolean;
  canApprove?: boolean;
}

interface ReviewFigure {
  key: string;
  cropUrl: string;
  decision: string;
  visible: boolean;
  override: 'man' | 'blur' | null;
  faceMale: number | null;
  bodyMale: number | null;
  priority?: boolean;
  start?: number;
  end?: number;
  /** KNOWN_PEOPLE: recognised from the list of known people */
  known?: { id: string; name: string; label: 'man' | 'woman'; score: number } | null;
  /** KNOWN_PEOPLE: the figure has a clear face, so it can be put on the list */
  canAddKnown?: boolean;
}

/** A person on the list of known people (without the face prints, which stay on the server). */
export interface KnownPerson {
  id: string;
  name: string;
  label: 'man' | 'woman';
  prints: number;
  addedBy?: string;
  addedAt?: string;
}

const DECISIONS: Record<string, string> = {
  man: 'גבר', likely_man: 'כנראה גבר', woman: 'אישה', uncertain_gender: 'לא ודאי', person_without_clear_face: 'בלי פנים ברורות',
  manual_blur: 'טושטש ידנית', known_woman: 'אישה מהרשימה',
};

/**
 * Quick review of the figures the moderation found in one file: confirm or correct each one
 * ("גבר" = show, "טשטש" = hide). Saving re-processes the file and keeps the corrections as training data.
 */
@Component({
  selector: 'app-figure-review',
  imports: [NbCardModule, NbButtonModule, DatePipe, FormsModule, NgTemplateOutlet],
  templateUrl: './figure-review.component.html',
  styleUrl: './figure-review.component.scss'
})
export class FigureReviewComponent implements OnInit {
  fileId = '';
  figures: ReviewFigure[] = [];
  total = 0;
  loading = true;
  saving = false;
  /** STRICT_UNTIL_REVIEWED: the file is not shown normally to readers until a moderator saves, even without changes. */
  reviewed = true;
  strictMode = false;
  /** HOLD_VIDEOS_UNTIL_APPROVED: the state of this video (null for images and videos that are not held). */
  hold: HoldState | null = null;
  approving = false;
  /** A bulk approval waiting for the moderator's explicit confirmation (inline panel, no browser dialog). */
  pendingBulk: { kind: 'all' | 'likely'; keys: string[] } | null = null;
  /** pending choices: key -> 'man' | 'blur' | '' (remove correction) */
  choices: Record<string, 'man' | 'blur' | ''> = {};
  /** KNOWN_PEOPLE: the list exists on this site (the backend flag) */
  knownPeople = false;
  people: KnownPerson[] = [];
  /** the figure whose "add to the list" form is open, and its fields */
  adding: { key: string; label: 'man' | 'woman' | ''; name: string; busy: boolean; error: string } | null = null;
  /** figures put on the list in this dialog: key -> the name */
  added: Record<string, string> = {};

  constructor(
    public dialogRef: NbDialogRef<FigureReviewComponent>,
    private http: HttpClient,
    private toastr: NbToastrService,
  ) { }

  async ngOnInit() {
    try {
      const res = await firstValueFrom(this.http.get<{ figures: ReviewFigure[]; total: number; reviewed?: boolean; strictMode?: boolean; hold?: HoldState | null; knownPeople?: boolean; knownOnly?: boolean }>(`/api/admin/files/${this.fileId}/figures`));
      this.figures = res.figures || [];
      this.total = res.total || 0;
      this.reviewed = res.reviewed !== false;
      this.strictMode = !!res.strictMode;
      this.hold = res.hold ?? null;
      this.knownPeople = !!res.knownPeople;
      // KNOWN_PEOPLE: a file checked with the list is already shown to readers (only named men visible): no review is required
      if (res.knownOnly) this.reviewed = true;
      if (this.knownPeople) this.loadPeople();
    } catch {
      this.toastr.danger('', 'שגיאה בטעינת הדמויות');
    } finally {
      this.loading = false;
    }
  }

  label(f: ReviewFigure) {
    return DECISIONS[f.decision] ?? f.decision;
  }

  /** What the figure will be after saving: the pending choice, else the current correction / decision. */
  effective(f: ReviewFigure): 'man' | 'blur' | 'model' {
    const c = this.choices[f.key];
    if (c === 'man' || c === 'blur') return c;
    if (c === '') return 'model';  // correction removed: the model decides again on re-processing
    return f.visible ? 'man' : 'blur';
  }

  choose(f: ReviewFigure, value: 'man' | 'blur') {
    // Choosing what the model already decided (without a correction) is just a confirmation.
    this.choices[f.key] = value;
  }

  clear(f: ReviewFigure) {
    this.choices[f.key] = '';
  }

  /** Blurred figures waiting for the moderator that look like men (shown first). */
  get likelyMen() {
    return this.figures.filter(f => f.decision === 'likely_man' && !f.override);
  }

  /** Figures that are blurred now and not explicitly marked "blur" by a moderator. */
  private get blurredNotPinned() {
    return this.figures.filter(f => this.effective(f) === 'blur' && f.override !== 'blur' && this.choices[f.key] !== 'blur');
  }

  get blurredCount() {
    return this.blurredNotPinned.length;
  }

  /** "Approve all men in the file": asks for confirmation first; the choices are saved with the main button. */
  approveAllMen() {
    const keys = this.blurredNotPinned.map(f => f.key);
    if (keys.length) this.pendingBulk = { kind: 'all', keys };
  }

  /** Same, only for the "likely man" queue. */
  approveLikelyMen() {
    const keys = this.likelyMen.filter(f => this.effective(f) === 'blur').map(f => f.key);
    if (keys.length) this.pendingBulk = { kind: 'likely', keys };
  }

  confirmBulk() {
    if (!this.pendingBulk) return;
    for (const key of this.pendingBulk.keys) this.choices[key] = 'man';
    this.pendingBulk = null;
  }

  cancelBulk() {
    this.pendingBulk = null;
  }

  get changes() {
    return Object.keys(this.choices).length;
  }

  /** Saving is possible with changes, or (strict mode) just to confirm that the figures were reviewed. */
  get canSave() {
    return this.changes > 0 || (this.strictMode && !this.reviewed);
  }

  async save() {
    if (!this.canSave || this.saving) return;
    this.saving = true;
    try {
      await firstValueFrom(this.http.post(`/api/admin/files/${this.fileId}/figures`, { overrides: this.choices }));
      this.toastr.success('', this.changes ? 'התיקונים נשמרו, הקובץ מעובד מחדש' : 'הבדיקה נשמרה');
      this.dialogRef.close(true);
    } catch {
      this.toastr.danger('', 'שמירת התיקונים נכשלה');
    } finally {
      this.saving = false;
    }
  }

  /** "Approve publication" needs: the approver looked at the video as readers see it (in this check), and nothing is waiting to be saved. */
  get canApprove() {
    return !!this.hold?.held && !!this.hold.canApprove && !!this.hold.viewed && !this.hold.pending && this.changes === 0 && !this.approving;
  }

  get approveHint() {
    const h = this.hold;
    if (!h?.held) return '';
    if (h.pending) return 'הבדיקה האוטומטית עדיין רצה';
    if (this.changes > 0) return 'יש שינויים שלא נשמרו: שמור אותם קודם (השמירה מעבדת את הסרטון מחדש)';
    if (!h.viewed) return 'כדי לאשר: סגור את הרשת, לחץ \"הצג כמו הקוראים\" בסרטון והפעל אותו, וחזור לכאן';
    return 'ראית את הסרטון כפי שהקוראים יראו אותו';
  }

  async approve() {
    if (!this.canApprove) return;
    this.approving = true;
    try {
      await firstValueFrom(this.http.post(`/api/admin/files/${this.fileId}/approve`, {}));
      this.toastr.success('', 'הסרטון אושר לפרסום');
      this.dialogRef.close(true);
    } catch {
      this.toastr.danger('', 'האישור נכשל. ייתכן שהסרטון עובד מחדש מאז שצפית בו: צפה בו שוב');
    } finally {
      this.approving = false;
    }
  }

  // ---------- the list of known people ----------

  private async loadPeople() {
    try {
      const res = await firstValueFrom(this.http.get<{ people: KnownPerson[] }>('/api/admin/known-people'));
      this.people = res.people || [];
    } catch {
      this.people = [];
    }
  }

  /** The person as the list says NOW (renamed or relabelled since the check), else as the check recorded him / her. */
  knownNow(f: ReviewFigure) {
    const p = f.known ? this.people.find(x => x.id === f.known!.id) : undefined;
    return { name: p?.name ?? f.known?.name ?? '', label: p?.label ?? f.known?.label ?? 'man', removed: !!f.known && !!this.people.length && !p };
  }

  /** Names already on the list with this label (suggestions while typing). */
  namesFor(label: string) {
    return this.people.filter(p => p.label === label).map(p => p.name);
  }

  openAdd(f: ReviewFigure) {
    this.adding = { key: f.key, label: '', name: '', busy: false, error: '' };
  }

  cancelAdd() {
    this.adding = null;
  }

  /** The person with this exact name on the list (any label), if any. */
  private existing(name: string) {
    const n = name.trim().replace(/\s+/g, ' ');
    return this.people.find(p => p.name === n);
  }

  /** What the "add" button will do, in words (a new person, or one more picture of someone already on the list). */
  get addHint() {
    const a = this.adding;
    if (!a?.label || !a.name.trim()) return '';
    const p = this.existing(a.name);
    if (!p) return a.label === 'man' ? 'יתווסף לרשימה כגבר חדש: יוצג בכל מקום שבו יזוהה בוודאות' : 'תתווסף לרשימה כאישה: תטושטש תמיד';
    if (p.label !== a.label) return `"${p.name}" כבר ברשימה כ${p.label === 'man' ? 'גבר' : 'אישה'}: אפשר לשנות זאת רק בדף הרשימה`;
    return `תמונה נוספת של "${p.name}" (כבר ${p.prints} טביעות): עוזר לזהות אותו טוב יותר`;
  }

  get canAdd() {
    const a = this.adding;
    if (!a || a.busy || !a.label || !a.name.trim()) return false;
    const p = this.existing(a.name);
    return !p || p.label === a.label;
  }

  async confirmAdd(f: ReviewFigure) {
    const a = this.adding;
    if (!a || !this.canAdd) return;
    a.busy = true;
    a.error = '';
    const p = this.existing(a.name);
    const body = p ? { fileId: this.fileId, key: f.key, personId: p.id, label: a.label }
                   : { fileId: this.fileId, key: f.key, label: a.label, name: a.name };
    try {
      const saved = await firstValueFrom(this.http.post<KnownPerson>('/api/admin/known-people', body));
      this.added[f.key] = saved.name;
      // the same decision for this file at once (saved with the main button): a man on the list is shown, a woman is blurred
      this.choices[f.key] = a.label === 'man' ? 'man' : 'blur';
      this.adding = null;
      await this.loadPeople();
      this.toastr.success('', a.label === 'man' ? `"${saved.name}" נוסף לרשימה כגבר` : `"${saved.name}" נוספה לרשימה כאישה`);
    } catch (e: any) {
      a.busy = false;
      a.error = e?.status === 422 ? 'אין לדמות הזאת פנים ברורות מספיק כדי להוסיף אותה' : 'ההוספה נכשלה';
    }
  }

  time(s?: number) {
    if (s === undefined) return '';
    const m = Math.floor(s / 60);
    return `${m}:${String(Math.floor(s % 60)).padStart(2, '0')}`;
  }
}
