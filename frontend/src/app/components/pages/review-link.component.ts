import { AfterViewInit, Component, ElementRef, inject, ViewChild } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { MediaModerationService } from '../../services/media-moderation.service';
import { NbLayoutModule } from '@nebular/theme';
import { AuthService } from '../../services/auth.service';

/**
 * /review/<fileId>: the link in the "video waits for approval" notification. Shows the video with the moderator's bar
 * ("הצג כמו הקוראים", "בדיקת דמויות" with the approve button), the same as under the message.
 */
@Component({
  selector: 'app-review-link',
  // nb-layout: the dialogs of the moderator's bar (figure review, manual blur) need it, Nebular has no place to open them without it
  imports: [NbLayoutModule, RouterLink],
  template: `
    <nb-layout><nb-layout-column>
    <nav class="review-back" aria-label="ניווט"><a routerLink="/">← חזרה לערוץ</a></nav>
    <div class="review-page">
      <h5>{{ title }}</h5>
      <div #host class="review-host"></div>
      @if (message) { <p class="review-message">{{ message }}</p> }
    </div>
    </nb-layout-column></nb-layout>
  `,
  styles: [`.review-back { max-width: 640px; margin: 12px auto 0; padding: 0 16px; } .review-back a { color: var(--tc-link, #1d4ed8); text-decoration: underline; } .review-page { max-width: 640px; margin: 24px auto; padding: 0 16px; } .review-message { color: var(--tc-warn-fg, #7a5200); }`],
})
export class ReviewLinkComponent implements AfterViewInit {
  private route = inject(ActivatedRoute);
  private moderation = inject(MediaModerationService);
  private auth = inject(AuthService);
  @ViewChild('host') host?: ElementRef<HTMLElement>;
  message = '';
  title = 'סרטון לבדיקה ואישור';

  async ngAfterViewInit() {
    const id = this.route.snapshot.paramMap.get('fileId') ?? '';
    const el = this.host?.nativeElement;
    if (!/^[0-9a-f]{40}$/.test(id) || !el) {
      this.message = 'הקישור אינו תקין';
      return;
    }
    const user = await this.auth.loadUserInfo().catch(() => undefined);
    if (!user?.privileges?.['moderator'] && !user?.privileges?.['reviewer']) {
      this.message = 'הדף הזה למנחים ולמאשרים בלבד';
      return;
    }
    // ?kind=image: an image that waits for a review (the banner for approvers); otherwise a video, as in the notification link
    const isImage = this.route.snapshot.queryParamMap.get('kind') === 'image';
    if (isImage) this.title = 'תמונה לבדיקה';
    const media = document.createElement(isImage ? 'img' : 'video');
    media.setAttribute('src', `/api/files/${id}`);
    el.appendChild(media);
    await this.moderation.decorate(el, true);
  }
}
