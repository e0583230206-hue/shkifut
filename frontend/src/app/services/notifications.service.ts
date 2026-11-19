import { SoundService } from './sound.service';
import { HttpClient } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { NbToastrService } from '@nebular/theme';
import { firstValueFrom } from 'rxjs';
import { FirebaseApp, FirebaseOptions, initializeApp } from 'firebase/app';
import { getMessaging, onMessage, getToken, deleteToken } from 'firebase/messaging';


interface NotificationsConfig {
  enableNotifications: boolean,
  vapid?: string,
  firebaseConfig?: FirebaseOptions,
}

@Injectable({
  providedIn: 'root'
})
export class NotificationsService {
  public initialized = false;
  private app: FirebaseApp | null = null;
  private messaging: any;
  public config: NotificationsConfig | null = null;

  constructor(
    private http: HttpClient,
    private tostrService: NbToastrService,
    private sound: SoundService,
  ) { }

  async init() {
    if (this.initialized) return;

    await firstValueFrom(this.http.get<NotificationsConfig>('/api/channel/notifications-config'))
      .then((config) => {
        this.config = config;
      });

    if (!this.config) return;

    if (this.config.enableNotifications) {
      if (!this.config.firebaseConfig) return;

      this.app = initializeApp(this.config.firebaseConfig);
      this.messaging = getMessaging(this.app);
      this.initialized = true;
      this.refreshState();

      // The page is open: the browser shows no notification (and no sound) for a message that arrives in an open tab,
      // so the reader gets it here. Only readers who turned notifications on receive messages at all.
      onMessage(this.messaging, (payload) => {
        if (!this.enabled) return;
        const title = payload.data?.['title'] || 'שקיפות';
        const body = payload.data?.['body'] || '';
        this.tostrService.info(body, title, { duration: 6000 });
        this.sound.play('channel');   // each kind of notification has its own sound, chosen in the personal settings
      });
      return;
    }
    return;
  }


  // Per device: "on" is remembered in this browser only, so each reader decides for themselves.
  public enabled = false;
  private audio?: AudioContext;

  // A short two-tone chime. Browsers let a page play sound only after the reader has clicked or typed on it;
  // before that the call is silently skipped (no error shown).
  private playChime() {
    try {
      if (!this.audio) {
        const Ctx = window.AudioContext || (window as any).webkitAudioContext;
        if (!Ctx) return;
        this.audio = new Ctx();
      }
      const ctx = this.audio;
      if (ctx.state === 'suspended') ctx.resume().catch(() => { /* still blocked: no sound */ });
      [880, 1175].forEach((freq, i) => {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.frequency.value = freq;
        gain.gain.value = 0.0001;
        gain.gain.exponentialRampToValueAtTime(0.2, ctx.currentTime + 0.02 + i * 0.15);
        gain.gain.exponentialRampToValueAtTime(0.0001, ctx.currentTime + 0.14 + i * 0.15);
        osc.connect(gain).connect(ctx.destination);
        osc.start(ctx.currentTime + i * 0.15);
        osc.stop(ctx.currentTime + 0.16 + i * 0.15);
      });
    } catch { /* sound blocked or unsupported: the on-screen message is still shown */ }
  }
  private readonly storageKey = 'notifications-token';

  private storedToken(): string {
    try { return localStorage.getItem(this.storageKey) || ''; } catch { return ''; }
  }

  private storeToken(token: string) {
    try {
      if (token) localStorage.setItem(this.storageKey, token);
      else localStorage.removeItem(this.storageKey);
    } catch { /* storage blocked: the switch still works for this visit */ }
  }

  private readonly offKey = 'notifications-off';

  private isOff(): boolean {
    try { return localStorage.getItem(this.offKey) === '1'; } catch { return false; }
  }

  private setOff(off: boolean) {
    try {
      if (off) localStorage.setItem(this.offKey, '1');
      else localStorage.removeItem(this.offKey);
    } catch { /* storage blocked */ }
  }

  // Called after init: the bell is "on" if this browser allows notifications and the reader did not switch them off.
  // A reader who allowed notifications before the switch existed has no saved token: the browser's own token is picked up.
  async refreshState() {
    this.enabled = false;
    if (typeof Notification === 'undefined' || Notification.permission !== 'granted' || this.isOff()) return;
    if (this.storedToken()) {
      this.enabled = true;
      return;
    }
    try {
      const token = await getToken(this.messaging, { vapidKey: this.config?.vapid });
      if (token && await this.subscribeNotifications(token)) {
        this.storeToken(token);
        this.enabled = true;
      }
    } catch { /* stays off: one click turns it on */ }
  }

  // One click: on -> off, off -> on.
  async toggle() {
    if (this.enabled) {
      await this.turnOff();
    } else {
      await this.turnOn();
    }
  }

  private async turnOn() {
    if (typeof Notification === 'undefined') {
      this.tostrService.warning("", 'הדפדפן הזה לא תומך בהתראות');
      return;
    }
    if (Notification.permission === 'denied') {
      this.tostrService.warning("", 'ההתראות חסומות בדפדפן. לחצו על המנעול ליד כתובת האתר ושנו ל"אפשר"');
      return;
    }
    try {
      const permission = await Notification.requestPermission();
      if (permission !== 'granted') return;
      const token = await getToken(this.messaging, { vapidKey: this.config?.vapid });
      if (!token || !(await this.subscribeNotifications(token))) throw new Error('no token');
      this.storeToken(token);
      this.setOff(false);
      this.enabled = true;
      this.tostrService.success("", 'התראות הופעלו');
    } catch {
      this.tostrService.danger("", 'שגיאה בהגדרת התראות!');
    }
  }

  private async turnOff() {
    const token = this.storedToken();
    try {
      if (token) {
        await firstValueFrom(this.http.post('/api/channel/notifications-unsubscribe', { token }));
      }
      try { await deleteToken(this.messaging); } catch { /* already gone */ }
      this.storeToken('');
      this.setOff(true);
      this.enabled = false;
      this.tostrService.success("", 'התראות כובו');
    } catch {
      this.tostrService.danger("", 'שגיאה בכיבוי התראות, נסו שוב');
    }
  }

  async subscribeNotifications(token: string): Promise<boolean> {
    if (!token) return false;
    return firstValueFrom(this.http.post<boolean>('/api/channel/notifications-subscribe', { token }))
  }

}