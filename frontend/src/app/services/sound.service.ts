import { Injectable } from '@angular/core';

/** Every kind of notification has its own sound, so it can be told without looking. */
export type SoundKind = 'channel' | 'reply' | 'broadcast' | 'chat' | 'mention' | 'media' | 'inbox';
export type SoundName = 'none' | 'chime' | 'bell' | 'pop' | 'ding' | 'knock' | 'rise' | 'soft' | 'drop';

export const SOUND_KINDS: { kind: SoundKind; label: string; staff?: boolean }[] = [
  { kind: 'channel', label: 'הודעה חדשה בערוץ' },
  { kind: 'reply', label: 'תשובה לפנייה שלי' },
  { kind: 'broadcast', label: 'הודעה מההנהלה' },
  { kind: 'chat', label: 'הודעה בצ׳אט הצוות', staff: true },
  { kind: 'mention', label: 'תייגו אותי בצ׳אט', staff: true },
  { kind: 'media', label: 'מדיה ממתינה לבדיקה', staff: true },
  { kind: 'inbox', label: 'פנייה או דיווח חדשים', staff: true },
];

export const SOUND_NAMES: { name: SoundName; label: string }[] = [
  { name: 'chime', label: 'פעמונית' }, { name: 'bell', label: 'פעמון' }, { name: 'pop', label: 'בועה' },
  { name: 'ding', label: 'דינג' }, { name: 'knock', label: 'דפיקה' }, { name: 'rise', label: 'עולה' },
  { name: 'soft', label: 'רך' }, { name: 'drop', label: 'טיפה' }, { name: 'none', label: 'בלי צליל' },
];

const DEFAULTS: Record<SoundKind, SoundName> = {
  channel: 'chime', reply: 'soft', broadcast: 'bell', chat: 'pop', mention: 'rise', media: 'ding', inbox: 'knock',
};

// [frequency, start (s), length (s), wave]
type Note = [number, number, number, OscillatorType];
const SOUNDS: Record<Exclude<SoundName, 'none'>, Note[]> = {
  chime: [[880, 0, .14, 'sine'], [1175, .15, .18, 'sine']],
  bell: [[660, 0, .5, 'triangle'], [1320, 0, .35, 'sine']],
  pop: [[520, 0, .07, 'sine'], [780, .06, .08, 'sine']],
  ding: [[1568, 0, .28, 'sine']],
  knock: [[220, 0, .06, 'square'], [220, .13, .06, 'square']],
  rise: [[523, 0, .1, 'sine'], [659, .1, .1, 'sine'], [784, .2, .16, 'sine']],
  soft: [[440, 0, .3, 'sine']],
  drop: [[1200, 0, .09, 'sine'], [600, .07, .14, 'sine']],
};

const KEY = 'tc-sounds';

/**
 * Short sounds made in the page (no files, no outside service, so a filter cannot block them). The choice is per device.
 * Browsers play sound only after the person clicked or typed in the page: the first such action opens the sound.
 */
@Injectable({ providedIn: 'root' })
export class SoundService {
  on = true;
  choice: Record<SoundKind, SoundName> = { ...DEFAULTS };
  private ctx?: AudioContext;
  private last = 0;

  constructor() {
    try {
      const s = JSON.parse(localStorage.getItem(KEY) || 'null');
      if (s) { this.on = s.on !== false; this.choice = { ...DEFAULTS, ...(s.choice || {}) }; }
    } catch { /* defaults */ }
    const unlock = () => { this.context()?.resume().catch(() => undefined); };
    window.addEventListener('pointerdown', unlock, { once: true, capture: true });
    window.addEventListener('keydown', unlock, { once: true, capture: true });
  }

  save() {
    try { localStorage.setItem(KEY, JSON.stringify({ on: this.on, choice: this.choice })); } catch { /* this device only */ }
  }

  /** a notification of this kind arrived (several at once make one sound) */
  play(kind: SoundKind) {
    if (!this.on) return;
    const now = Date.now();
    if (now - this.last < 1500) return;
    this.last = now;
    this.sound(this.choice[kind] ?? DEFAULTS[kind]);
  }

  /** the sample button in the settings (also when sounds are off) */
  sound(name: SoundName) {
    if (name === 'none') return;
    const ctx = this.context();
    if (!ctx) return;
    try {
      if (ctx.state === 'suspended') ctx.resume().catch(() => undefined);
      for (const [f, start, len, wave] of SOUNDS[name]) {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        const t = ctx.currentTime + start;
        osc.type = wave;
        osc.frequency.value = f;
        gain.gain.setValueAtTime(0.0001, t);
        gain.gain.exponentialRampToValueAtTime(wave === 'square' ? 0.08 : 0.22, t + 0.015);
        gain.gain.exponentialRampToValueAtTime(0.0001, t + len);
        osc.connect(gain).connect(ctx.destination);
        osc.start(t);
        osc.stop(t + len + 0.02);
      }
    } catch { /* no sound on this device: the message on the screen is still shown */ }
  }

  private context(): AudioContext | undefined {
    if (!this.ctx) {
      const C = window.AudioContext || (window as any).webkitAudioContext;
      if (!C) return undefined;
      this.ctx = new C();
    }
    return this.ctx;
  }
}
