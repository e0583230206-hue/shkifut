# התקדמות: עבודת לילה לפי NIGHT_PLAN.md

עודכן: 2026-10-19. החלק "מצב מעודכן" נבדק מול השרת והקוד. מהכותרת "מצב נוכחי" ומטה זה יומן הלילה מ-11-12.10, ולא עודכן.

## מצב מעודכן (19.10.2026, נבדק מול השרת)

### בוצע בפועל ונבדק בשרת הדמו
- **האתר פתוח** לכל חשבון גוגל, לקריאה בלבד ועם התחברות. בקובץ `.env` ובקונטיינר הרץ: `PRIVATE_SITE=false`, `ALLOWED_EMAILS` ריק. בהגדרות במסד: `require_auth=1`. אנונימי מקבל 401 בכל ה-API ובקבצים, ודף ההתחברות נגיש. הבעלים דיווח שהכניסה והקריאה עובדות.
- **`NOINDEX_SITE=1`:** `X-Robots-Tag: noindex, nofollow`, `robots.txt` עם `Disallow: /`, ו-`sitemap.xml` מחזיר 404 (נבדק מבחוץ).
- **nginx:** הגבלות קצב לאתר הזה בלבד (`conf.d/thechannel-limits.conf` ושני snippets), `nginx -t` עובר, וההגבלות טעונות בתצורה. גיבוי: `/root/nginx-backups/nginx-before-limits-20261019-103220.tgz`. **לא נוסו בעומס:** 300 בקשות מהירות לא הפעילו אותן.
- **הודעות:** 49 הודעות בדיקה והד של הגשר (1, 7, `!מחק`, `!ערוך`, "מעדכן הודעה", "הודעה עודכנה", "לא נמצאה במערכת") מסומנות מחוקות, עם גיבוי מסד קודם (`/var/backups/thechannel/db-pre-cleanup-20261019-102850.tgz`). בבדיקה חוזרת לא נמצאו הודעות הד חדשות שלא נמחקו (571 הודעות בסך הכל).
- **`HOLD_VIDEOS_UNTIL_APPROVED=1`, `STRICT_UNTIL_REVIEWED=1`, `DECISION_V2=1`:** דלוקים. מאשר יחיד: הבעלים (`APPROVER_EMAILS` ריק). התראת טקסט לצ'אט הפרטי נשלחת מה-backend לגשר: ב-19.10 ב-10:55 ה-backend רשם שליחה והגשר רשם `gchat posted`. **הגעת ההודעה לצ'אט עצמו לא אושרה על ידי הבעלים.**
- **בדיקת דליפה בשרת:** רק מדגם אחד (`short.mp4`, רמה מחמירה): 0 דליפות אמיתיות, 0 אזורים לא מכוסים. לא בדיקה מלאה.
- **תור הבדיקה האוטומטית:** שירות אחד על מעבד אחד. ברגע הבדיקה האחרון: 7 קבצים ממתינים.

### נבדק מקומית בלבד, לא בדמו
- זרימת "סרטונים ממתינים לאישור": 404 לקורא, "אשר פרסום" רק אחרי "הצג כמו הקוראים", איפוס אחרי תיקון או "בדוק מחדש" או החלטה ידנית (כ-50 בדיקות API, 9 תרחישי גשר, צילומי מסך ב-`D:\shkifut-private\screenshots-hold`). בדמו נבדקו רק העלאה דרך ממשק הגשר, סימון `holdRequired` וטשטוש מלא של תמונה עם אנשים תחת STRICT.
- **"מחוברים" (מנהלים בלבד), נפרס ב-22.10:** `backend/presence.go`, לשונית בלוח הניהול, `tests/e2e_presence.py` (13 בדיקות) וצילום ב-`D:\shkifut-private\screenshots-presence`. נשמר 30 יום ונמחק אוטומטית. נוסף משפט בעמוד הפרטיות (טיוטה).

- **מצב תצוגה בהיר / כהה / לפי המערכת:** כפתור בכותרת ליד החיפוש, הבחירה נשמרת בדפדפן, ברירת מחדל בהיר (ענף `theme-switcher`: `theme.service.ts`, `themes.scss`, משתני צבע `--tc-*` במקום צבעים קבועים). נבדק בדפדפן אמיתי (`tests/ui/theme_check.mjs`, 16 בדיקות). נפרס ב-22.10.

### מתוכנן / פתוח (לא בוצע)
- **`require_auth_for_view_files=1`** כהגנה כפולה על קבצים: הוצע, לא בוצע.
- **בדיקת דליפה מלאה** (`protest.mp4`, `long.mp4`) בשרת: נדחתה בגלל עומס.
- **אימות בדמו כקורא אמיתי:** הסרטון המוחזק (404 לקורא), כפתור "אשר פרסום" והגעת ההתראה לצ'אט.
- **גוגל ונטפרי:** לא ידוע אם מסך ההסכמה של גוגל מאפשר כניסה לכל חשבון (או רק למשתמשי בדיקה), ונטפרי חוסם את הדומיין מהמחשב של הבעלים וכנראה גם מקוראים מאחורי נטפרי.
- "מבט שני" לאירועים בסרטון (988adca1: 21 מתוך 32 אירועים נעלמים, דורש אימות על סרטונים עם נשים) ועוד נתוני תיוג.
- **תיעוד שלא עודכן:** `MORNING_REPORT.md` (עדיין אומר שמודלי Intel לא נבדקו), `README.md` ו-`SET.md` (של הפרויקט המקורי).

### רקע: עבודת "גברים שטושטשו כנשים" (ענף `moderation-vote-fix`, מוזג ל-`main`)
- הסיבה העיקרית: מודל הגוף (`is_male`) גבר על פנים ברורות. ברמה המחמירה כ-85% מהדמויות ב-14 קבצים של גברים בלבד טושטשו (98% בקהל).
- `DECISION_V2`: התווית "כנראה גבר" (לפחות 2 צפיות ברורות, 60 פיקסלים ומעלה). **השחרור האוטומטי לא משתנה** (נבדק על 3,211 דמויות, 0 הבדלים). דמויות "כנראה גבר" נשארות מטושטשות ועולות ראשונות בתור המנחים.
- מסך בדיקת הדמויות: תור צהוב, "אשר את כל הגברים", "אשר את כל ה'כנראה גבר'" (ממלאים בחירות בלבד, השמירה נפרדת), סקירה בלי שינויים ופאנל אישור. סימון "קהל" (`needs_review`) תמיד פעיל.
- `STRICT_UNTIL_REVIEWED`: עד שמנחה סקר, קוראים מקבלים רק טשטוש מלא, וסרטון קהל מוסתר. רק מחמיר יותר.
- החלטה ידנית עוצרת את הבדיקה האוטומטית, עבודת מנחה קודמת לתור, וכתובת המדיה כוללת `rev`. כפתור "הצג כמו הקוראים". `deploy/tunnel.ps1` מתחבר מחדש לבד.
- החלטות מחייבות: `CLAUDE.md`. פירוט טכני: `moderation/README.md`.

## מצב נוכחי (מה כבר קיים)
- הרצה מקומית: `docker compose -f docker-compose.local.yml up -d`, ואז http://localhost:18080. הכניסה למנהל בפיתוח: `/auth/dev-login` (`DEV_LOGIN=true` ב-.env).
- מערכת טשטוש אזורית:
  - קבצים: `moderation/app/` (`analyzer.py`, `regional.py`, `server.py`), `backend/moderation.go`, `frontend/src/app/services/media-moderation.service.ts`.
  - רמות החמרה (מחמיר / רגיל / מקל), כפתור "בדוק מחדש", וכפתורי "פתח לכולם" / "טשטוש אזורי" / "טשטוש מלא".
  - בדיקות וסקריפטי עזר: בתיקיית ה-scratchpad של סשן קודם, `tests/run_regional.py` (בדיקת דליפה על כל פריים) ו-`tests/spot.py`. כדאי להעביר אותם לתוך הפרויקט, ל-`moderation/tests/`.
  - תיעוד: `moderation/README.md`.
- מודל גוף (OpenVINO person-attributes-recognition-crossroad-0230, Apache-2.0): הקוד מוכן, אבל נטפרי חוסם את קובץ ה-.bin. התקנה: `python moderation/fetch_body_model.py <xml> <bin>`.
- רישוי: InsightFace (מודלי פנים) לא-מסחרי. YOLOv8 תחת AGPL.

## אילוצים שחייבים לזכור
- נטפרי: לא לעקוף חסימות. תמונות עם נשים נחסמות להורדה. אין להציג בצ'אט פריימים שעלולים להכיל נשים.
- ~~לא לגעת בשרת 45.93.95.182.~~ **כבר לא נכון** (19.10.2026): דמו רץ שם ב-`/opt/thechannel` באישור המשתמש. עדיין אסור לגעת בשירותים האחרים בשרת (nginx, אפליקציות Node ב-3000/3001, WAHA), ואסור לפרוס בלי אישור מפורש. ראו `CLAUDE.md`.
- סודות: `.env`, `certs/` ו-`channel_data/` ב-.gitignore.

## שלבים
- [x] שלב א: NIGHT_PLAN.md, PROGRESS.md, run-night.ps1. הלולאה לא הופעלה: הפעלה אוטומטית של סוכן לא-מפוקח נחסמה, וממתינה להחלטת המשתמש.
- [x] 1. אתר מוכן לייצור: הגנות ייצור וחבילת העלאה בוצעו. נשארו: ניהול, פרסומות, צור קשר, SEO, עמודים, API לגשר, ניקוי מדיה, בדיקות
- [x] 2. רישוי מודלים (מודל המגדר של Intel ייבדק בשרת)
- [x] 3. שיפור הטשטוש (מדים: בשרת, עם מודל הגוף)
- [x] סיום: MORNING_REPORT.md ו-ALL_DONE.txt

## יומן ביצוע (לילה)
- `09c9ca3` **הגנות ייצור.** במצב `APP_ENV=production` השרת מסרב לעלות עם DEV_LOGIN או עם SECRET_KEY קצר (שני המקרים נבדקו). נוספו cookie עם Secure ו-SameSite=Lax, כותרות אבטחה (נבדקו), ו-`PUBLIC_URL` לכתובת ה-redirect של Google. kvrocks מקובע לגרסה 2.17.0 גם מקומית וגם בייצור.
- **חבילת העלאה:**
  - `deploy/install.sh` ו-`deploy/backup.sh`: עברו shellcheck.
  - `deploy/nginx-site.conf.template`: עבר `nginx -t`, כולל הפניית www לכתובת הראשית.
  - `deploy/upload.ps1`: פקודה אחת מהמחשב.
  - `docs/DEPLOY.md` ו-`docs/GOOGLE_OAUTH.md`.
  - הגיבוי נבדק מול ה-stack המקומי, והשחזור נבדק ל-volume זמני: הנתונים זהים.
  - תוקנה שגיאת תחביר ב-`run-night.ps1` (`$round:`).

- **API לגשר:**
  - תוקן באג קיים: הודעה בלי `timestamp` נשמרה עם התאריך 0001-01-01.
  - הודעה מהגשר שולחת עכשיו webhook ו-push כמו הודעה רגילה.
  - טקסט ריק מחזיר 400, ומפתח שגוי מחזיר 401.
  - תיעוד: `docs/BRIDGE_API.md`, עם דוגמת Node.
  - בדיקה: `tests/e2e_bridge.py`, 9/9 עברו.

- **פאנל הניהול:**
  - תוקן באג אבטחה מהקוד המקורי: ההרשאות נשמרו ב-cookie לשלושים יום, ולכן שלילת הרשאה לא נכנסה לתוקף עד יציאה מהמערכת. עכשיו כל בדיקה קוראת את רשימת ההרשאות העדכנית.
  - בדיקה: `tests/e2e_admin.py`, 19/19 עברו. נבדקו פרטי ערוץ, הגדרות, מתן ושלילה של הרשאות, עריכה ומחיקה של הודעות, דיווחים, סטטיסטיקות, אימוג'ים והודעה מתוזמנת.

- **צור קשר:**
  - טופס לקוראים: כפתור המעטפה בכותרת. אם הוגדר `contact_us` עם כתובת http, הכפתור עדיין מפנה אליה.
  - פניות בפאנל הניהול (תפריט "פניות"), למנחה ומעלה: פתוחות או הכל, וסימון כטופל.
  - הגנה מספאם: שדה חבוי, זמן מילוי מינימלי, 5 פניות לשעה מכל IP, הגבלות אורך, ועד 3 קישורים.
  - נוסף `middleware.RealIP`, כדי לקבל את כתובת ה-IP האמיתית מאחורי nginx.
  - בדיקה: `tests/e2e_contact.py`, 12/12 עברו.
  - **לא נבדק עדיין:** תצוגת הטופס בדפדפן.

- **SEO ועמודים:**
  - תגיות meta נוצרות בשרת (`backend/seo.go`): title, description, Open Graph לתצוגה מקדימה בוואטסאפ, canonical ו-noscript.
  - לכל הודעה יש כתובת `/m/<id>` עם כותרת ותמונה משלה. התמונה מוגשת דרך `/api/files`, כך שהיא מטושטשת כשצריך. "העתק קישור" מעתיק עכשיו את הכתובת הזאת.
  - `sitemap.xml` (5,000 ההודעות האחרונות, בלי מחוקות) ו-`robots.txt`.
  - כתובת לא קיימת מחזירה 404 אמיתי, עם עמוד "הדף לא נמצא".
  - נוספו עמודי מדיניות פרטיות ותנאי שימוש (טיוטות), עם קישורים בכותרת.
  - תוקן באג מהקוד המקורי: `custom_title` מחק את תגית ה-title במקום למלא אותה.
  - כשמוגדר "חובת התחברות", תוכן ההודעות לא נחשף לסורקים.
  - בדיקה: `tests/e2e_seo.py`, 18/18 עברו, כולל escaping של HTML. בדיקות הגשר ו-"צור קשר" עברו שוב.

- **פרסומות:**
  - טאב "פרסומות" בפאנל הניהול, עם הפעלה וכיבוי.
  - שני סוגי פרסומת: עמוד פרסומת (iframe), או קוד הטמעה של רשת פרסום כמו מגנט.
  - פרסומת בין ההודעות כל N הודעות, עם גובה שניתן להגדיר.
  - קוד ההטמעה רץ ב-iframe עם sandbox בלי allow-same-origin, כך שאין לו גישה לעוגיות ולדף.
  - תוקן באג מהקוד המקורי: עמודת פרסומת ריקה הופיעה גם כשלא הוגדרה פרסומת.
  - תוקנה אזהרת NG8011: בלולאה היו שני אלמנטים בשורש, כך שההקרנה לרשימת ההודעות לא עבדה נכון.
  - בדיקה: `tests/e2e_ads.py`, 5/5 עברו.
- **בדיקת דפדפן:** `tests/ui/run_ui.sh` (Chromium בלי ממשק, דרך DevTools), 20/20 עברו.
  - נבדקו: הודעות, טופס "צור קשר", פרסומות ובידודן, עמודי פרטיות ותנאים, עמוד 404, `/m/<id>`, טאבי הניהול ובורר רמת ההחמרה.
  - ההגדרות נשמרות לפני הבדיקה ומשוחזרות אחריה, גם אם הריצה נקטעה באמצע.
  - הקפאה שנראתה בבדיקה נבעה מ-`/dev/shm` קטן מדי ב-Docker (ERR_INSUFFICIENT_RESOURCES), ולא מבאג באתר. תוקן בהגדרות הבדיקה.
  - `/m/<id>` מומש מחדש כקומפוננטה שמנווטת, במקום פונקציית redirectTo.
- **תקלה: כונן C התמלא (100%), ו-Docker קרס.**
  - פיניתי רק דברים שאני יצרתי: מטמון בניית Go (0.7GB), ו-20GB של build cache בתוך Docker (שכבות torch מבניית המודלים, שכבר יוצאו).
  - Docker עלה מחדש, והנתונים שלמים.
  - **צריך ממך:** כונן C כמעט מלא בנתונים שלך. מומלץ להעביר את דיסק Docker לכונן D: ב-Docker Desktop, Settings ← Resources ← Disk image location.

- **ניקוי מדיה יתומה (`backend/cleanup.go`):**
  - רץ פעם ביום. נמחקות רק העלאות בנות יותר מ-`MEDIA_CLEANUP_DAYS` ימים (ברירת מחדל 7), שאף הודעה לא מפנה אליהן. נחשבות גם הודעות מחוקות, הודעות מתוזמנות והלוגו.
  - קובץ התוכן נמחק רק אם אף העלאה אחרת לא משתמשת בו.
  - יומן המחיקות: `logs/media-cleanup.yaml`.
  - למנהל יש `POST /api/admin/media/cleanup`. ברירת המחדל היא dry-run, שלא מוחק כלום.
  - בדיקה: `tests/e2e_cleanup.py`, 10/10 עברו.

- **נגישות וביצועים:**
  - alt לתמונות, aria-label לווידאו, לשמע ולכפתורי אייקון, ו-loading=lazy לתמונות.
  - קבצי JS/CSS עם hash בשם נשמרים במטמון לשנה (immutable).
  - הוגדר gzip בתבנית nginx (עבר `nginx -t`).
  - בדיקת הדפדפן עברה שוב, 20/20.

- **רישוי (סעיף 2), commit `8770d07`:**
  - כל רכיב בוחר מודל ברישיון מסחרי אם הוא מותקן: YOLOX-s (Apache-2.0), YuNet (MIT), ו-Intel OMZ gender ו-PAR (Apache-2.0).
  - `moderation/fetch_models.py` מתקין עם checksum רשמי. נטפרי חוסם כאן את קבצי Intel, אבל בשרת הם ירדו.
  - **השוואה:** YOLOX+YuNet מהירים פי 1.8 ומזהים יותר דמויות. בבדיקת דליפה מלאה נמצאו 4 דליפות אמיתיות: דמויות זעירות שהבזיקו בין פריימים שנדגמו.
  - **התיקון:** במחמיר מורץ זיהוי אנשים גם על כל פריים שני (`dense_person_step=2`). בדיקת דליפה חוזרת רצה עכשיו.
- **מסך בדיקת דמויות (סעיף 3):**
  - כפתור "בדיקת דמויות" ליד כל קובץ, למנהלים. נפתחת רשת תמונות של כל דמות, עם "גבר" / "טשטש" / "בטל תיקון", ואחרי השמירה הקובץ מעובד מחדש.
  - התיקונים נשמרים ב-metadata ומוחלים בכל הרצה חוזרת.
  - נתוני אימון: `training/<label>/*.jpg` ו-`training/labels.jsonl`.
  - בדיקה: `tests/e2e_review.py`, 9/9 עברו.

- **בדיקת דליפה סופית:** מחמיר, YOLOX+YuNet, זיהוי אנשים צפוף. 0 דליפות אמיתיות בשלושת הסרטונים: ההפגנה 627 פריימים, הקצר 20, הארוך 2,708.
- **רגרסיה מלאה:** כל בדיקות ה-API (7 קבצים) עברו, ובדיקת הדפדפן עברה 20/20.
- **stack ייצור מקומי** (`docker-compose.prod.yml` על 8090):
  - עלה תקין.
  - dev-login מחזיר 404.
  - כותרות האבטחה נשלחות.
  - האתר מאזין רק על 127.0.0.1.
  - הסביבה הוסרה אחרי הבדיקה.
- **ניקוי מדיה:** הגיל נמדד עכשיו לפי `uploadedAt`. התיקון נבע מבאג שבדיקת הרגרסיה תפסה.
- **MORNING_REPORT.md נכתב.**

## הבא בתור
הסתיים. ההמשך אצל המשתמש, לפי MORNING_REPORT.md: DNS, Google OAuth, העלאה, ובדיקת דליפה בשרת.

## Message layout, media and file access (branch `site-media-layout`, 22.10.2026, not deployed)
- Messages: one fixed width (390 px, shrinks to the screen on a phone), free height; pictures and videos use the full width of the message
  (click still opens them full screen). The server puts the display size in the address of every new upload (`?w=&h=`, `backend/mediadims/`),
  so the box has the right proportions before the file loads; older messages get a default box that is corrected once.
- Emoji: no hover list; a small smiley button next to "report" and "link" opens the list on a click or a tap. Reaction tags stay under the message.
- Files: texts are public, files only for logged-in readers, enforced in `serveFile` (setting `require_auth_for_view_files`, ON by default;
  `false` in the settings turns it off). A visitor sees a black box of the same size with "יש להתחבר כדי לצפות בקבצים". Side effect: link
  previews (WhatsApp) cannot fetch the picture of a message.
- Round profile picture next to every message and a reserved, empty logo slot in the header (no temporary logo).
- Tests: `tests/e2e_files_auth.py`, `tests/ui/layout_check.mjs` (desktop + phone screenshots, needs `tests/docker-compose.ui-test.yml` and
  `tests/ui/seed_ui_data.py`), `go test ./backend/mediadims/`, `node --test tests/unit/gallery.test.mjs`.

## Limits on the forms and preparation for Google (branch `seo-and-limits`, 22.10.2026)
- Report (logged-in accounts): the reason is 3-500 characters, the request at most 8 KB, the message must exist, only the message number and the reason are taken from the request (the
  client cannot set `closed`, `reporterId`, `id`), one report per account and message per day, 3 per 10 minutes and 10 per day per account, 30 a day per address, 300 an hour for the whole site.
  Contact form: message at most 2000 characters, body 16 KB, every try counted (30 per 10 min per address), delivered messages 3 per 10 min / 5 per hour / 15 per day per address, 100 an hour for the site.
  Code: `backend/formlimits/` (tested alone), `backend/form_limits.go`; tests `tests/e2e_form_limits.py`.
- Search engines: `robots.txt` leaves the pages and `/api/messages` open and closes `/api/files/`, `/api/admin/`, `/api/events`, `/api/user-info`, `/api/contact`, `/api/reactions/`, `/auth/`, `/login`, `/review/`;
  sitemap of the home page, privacy, terms and the messages; title "שקיפות - חדשות ועדכונים" and a description (replaced by the channel name / `custom_title` when set); canonical from `PUBLIC_URL`;
  `GOOGLE_SITE_VERIFICATION` (Search Console HTML tag) in every page; while files need a login no page mentions the address of a file (no `og:image`, also not the logo if it is a file).
  `NOINDEX_SITE=1` still switches everything off (robots `Disallow: /`, header, meta tag, no sitemap). Tests: `tests/e2e_seo.py`.

## Logo (branch `site-logo`, 22.10.2026, not deployed)
- Header: the animated logo (`frontend/public/brand/logo-animated.gif`, 480x166, 13 frames, shown 56 px high, 36 px on a phone, `alt="שקיפות"`; people with "reduce motion" get `logo-static.png`) replaces the empty slot;
  a channel logo set in the admin panel (`logoUrl`) still takes precedence. On a phone the buttons are smaller so that the logo, the text and all buttons fit in one row at 360 px.
- Next to every message: a round profile picture with the WHOLE logo inside, like a group icon (`brand/logo-profile.png` 72 px, 2x `logo-profile-2x.png`; 52 px on a phone): a white circle with the wide logo scaled to 88% of the diameter, so its corners stay inside the circle. (The lens alone was first used; a plain round crop of the wide logo cut its ends.)
- Icons: `favicon.ico` (16/32/48) and `favicon-32.png` from lens-192, `apple-touch-icon.png` (180x180, on white) from lens-512; linked in `index.html`; `/apple-touch-icon.png` is also served at the root.
  The favicon still follows the channel logo when one is set (`getFavicon`).
- The first files received had been replaced by NetFree ("התמונה לא נבדקה לפי הגדרותיך"); the real ones were checked: PNGs with a transparent circle, a real GIF89a with 13 frames and a loop.

## Participants number (branch `participants-offset`, not deployed)
`PARTICIPANTS_OFFSET` (env, default 0) is added to the "N משתתפים" in the header (`/api/channel/info`, field `views`), because the same audience reads in other groups too. Only the shown number changes; nothing stored, the admin statistics are not touched. Test: `tests/e2e_participants.py`.

## Push text and tab title (branch `push-text-and-title`, not deployed)
- Push notifications: the body is now plain and short (`backend/pushtext/`): media embeds, markdown, HTML and web addresses removed (an address becomes "קישור"), at most 140 characters cut at a word with "…";
  a picture / video / recording / poll without text gets a label ("📷 תמונה חדשה", "🎬 סרטון חדש", "🎧 הקלטה חדשה", "📊 סקר חדש"), a text with media gets the icon in front. The title is the channel name, or "שקיפות" when none is set.
- Tab title: the app no longer replaces the title that the server rendered (it showed "TheChannel" when the channel had no name, also to Google, which runs the page). On the home page the server title stays
  (custom title, else channel name, else "שקיפות - חדשות ועדכונים"); message, privacy and terms pages keep their own titles. Test: `tests/ui/title_check.mjs`; Go tests: `go test ./pushtext/`.

## Manual blur for images (branches `manual-blur`, `manual-blur-render`, `manual-blur-ui`; flag `MANUAL_BLUR`, off by default; not deployed)
Owners and approvers draw rectangles / ellipses on an image; the result is a separate file and is **added** to what the automatic check already blurs. See "MANUAL_BLUR" in
`moderation/README.md` and the deployment plan in `docs/MANUAL_BLUR_DEPLOY.md`.
- Stage 1 (backend): `backend/manual_blur.go`, `backend/manualblur/`, `GET|POST|DELETE /api/admin/files/{id}/manual-blur`, variant `manual`; a manual version is served only on the exact automatic result it was drawn on (status, check generation, check time, last decision by hand, base file).
- Stage 2 (service): `moderation/app/manual_image.py`, `POST /manual-image`; tests `moderation/tests/test_manual_image.py`, `tests/e2e_manual_blur_render.py`.
- Stage 3 (page): `components/admin/manual-blur/` (editor dialog: rectangle, ellipse, move, resize, delete, undo / redo, keyboard, touch, approximate preview, unsaved-changes question), `manual-blur-geometry.ts`; tests `tests/unit/manual-blur-geometry.test.mjs`, `tests/ui/manual_blur_ui.mjs`.
- Videos (keyframes, timeline) are a separate later stage.

## Manual blur for videos (branches `manual-blur-video`, `manual-blur-video-render`; flag `MANUAL_BLUR_VIDEO`, off by default; not deployed)
V1 (backend: tracks + keyframes, PCHIP checked against scipy, job / queue / commit with the signature check) and V2 (renderer in the moderation service with a self-check) are built and tested; V3 (the page: player, overlay, keyframes) and the timeline with thumbnails (V4) are next. See "MANUAL_BLUR_VIDEO" in `moderation/README.md`.

Manual blur for videos, stage V3 (branch `manual-blur-video-ui`; the page): `components/admin/manual-blur-video/` (editor dialog: the video with a layer to draw rectangles / ellipses, keyframes by moving or resizing at another second, smooth movement (PCHIP, same as the server), the end second, undo / redo, keyboard, touch, preview, a basic timeline, the render progress panel), `manual-blur-video-model.ts` (tested against scipy and the Go reference: `tests/unit/manual-blur-video-model.test.mjs`), a "טשטוש ידני מתרנדר..." badge in the media bar, `tests/ui/manual_blur_video_ui.mjs`. Deployment plan: `docs/MANUAL_BLUR_VIDEO_DEPLOY.md`. Thumbnails in the timeline, zoom and cancelling a render are next.

## Background polls, double media from the bot, browser extension (12.11.2026)
- **Backend:** `GET /api/messages?poll=1` is a background check (the browser extension asks once a minute): it counts no view (`addViewsToMessages`) and no "online" visit (`withPresence`). Every other request counts as before. Test: `backend/messages_poll_test.go` (`go test -run TestIsBackgroundPoll .`, needs any Redis). Deployed 12.11.2026 (backend image only).
- **Bridge:** the distribution bot sends one media twice with the same caption (standard quality, then HD seconds later: 1920x1080 / 3840x2160, 854x480 / 1280x720). `bridge/media-pair.js`: for the senders in `PAIR_SENDERS`, a media message with a caption waits `PAIR_WINDOW_MS` (default 30000); the larger version is published, the others are skipped. Off when `PAIR_SENDERS` is empty. Tests: `bridge/media-pair.test.mjs`, scenarios `pair`, `pair-other`, `pair-caption`, `pair-off` in `bridge/bridge.integration.cjs` (`bridge/run-tests.sh`). Deployed 12.11.2026 as a 3-day trial (`PAIR_SENDERS=120542803808311`); to switch off: empty `PAIR_SENDERS` in `/opt/bridge/docker-compose.yml`.
- **Browser extension (`extension/`, Manifest V3, not published):** a "שקיפות" item in Gmail's rail under Meet (hover = quick window, click = window docked in the bottom corner), toolbar icon (Gmail: the docked window, elsewhere: Chrome's side panel), text-only notifications with 14 sounds made in code, mute for any time, unread counter, chat-style list (oldest at the top, older ones load while scrolling up), reactions, report to the site, copy / share, images shown only as the reader version (`?view=public`, loaded as a local copy), light / dark / small-medium-large text. Settings stay in the browser; the only server it talks to is the site. Details of how to publish: Chrome Web Store (privacy-policy page needed; remove `http://localhost/*` and the site-address field first).

## The count of what waits for an approver no longer makes requests wait (12.11.2026, in the code, not deployed yet)
`GET /api/admin/hold/waiting` took 1.4 s on average and up to 22 s on the live site (971 requests in 6 hours), and `approve`, `figures`, `files/moderation`, `manual-blur` and the deletion of a message took 3-5 s now and then. Causes (`backend/waiting.go`):
- every count went through all 1850 metadata files and asked Redis for each of the 3023 messages in its own round trip (`deletedOnlyFileIDs`), once every 20 s, while holding `waitingMu`;
- `waitingInvalidate()` took the same lock, so every request that announces a change (approve, figures, manual blur, moderation, a deleted message) waited for the scan that was running. In the log all 5 slow calls of 24 h began inside a scan and ended with it.

Now: the last count is a snapshot read without a lock; when it is older than 20 s it is counted again in the background and the request gets the old one at once; after an announced change (`waitingInvalidate`, now only a counter) the request waits for a count that began after it, as before. The count reads only the metadata files that changed (modification time + size, a file changed in the last 2 s is read again), and asks the messages in batches of 500, and only when something waits, and only about those files. One count at a time (shared by all). `warmWaiting()` counts once at start.
Tests (`backend/waiting_perf_test.go`, any Redis): the answer is equal to the old implementation's on random data, also after files, messages and settings change; a quick rewrite with the same size and modification time is seen; with 1850 files and 3023 messages a request took 0.12 ms on average and 3.6 ms at worst (the old count: 6.2 s on the test machine), a count after an announced change 19 ms; many requests and changes at once (also with `-race` in a Linux container).

**A deleted message stops being checked (12-14.11.2026, in the code, not deployed yet):** deleting a message left the automatic check of its file in the queue (and the sweep queued it again after every restart), and the file stayed in the "waiting" counts until the slow count ran. `stopChecksOfDeletedFiles` (called from `afterMessageDeleted`, in the background) takes a file that no live message uses any more out of `moderation:pending`, stops the check that is running and tells the service to stop (`stopCheckOfDeletedFile`, `backend/moderation.go`); its status stays "pending", so readers get it blurred as before. `dropPendingChecksOfDeletedMessages` does the same once at start for what was left (on the live site one file of message 3091). A held message that was deleted keeps its "held" flag, so it would still be held if it were ever brought back. Tests: `backend/moderation_stop_test.go`.

## Review page: the whole message, and deleting it from there (2.12.2026, branch `codex/hold-new-video-messages`, commits `9107356` + `9783429`, DEPLOYED 2.12.2026)
The owner's decision: the review page (`/review-queue`, opened from the yellow waiting bar) shows the whole message of the chosen file (text and all its files, as in the channel: `app-message` with the moderator's bar under each file), so the reviewer understands what the media is; and **everyone who may open that page may delete the message from there**. In the channel only a Writer deletes, unchanged.
- Backend (`backend/review_message.go`, approvers only, the same check as the waiting list): `GET /api/admin/review/file-message/{fileid}` finds the newest live message that references the file (the `file_msgs:` index, checked again against the current text; before the index is built, the newest 20000 messages); `POST /api/admin/review/delete-message {fileId, messageId}` deletes only when the message still references that file (else 403), through `funcDeleteMessage` + `afterMessageDeleted`, and logs who deleted. `messageForPage` (in `messages.go`) is shared with `getMessage`.
- Page: a "מחק את ההודעה" button with a question (says how many files the message holds and that it cannot be undone); after deleting, a note and the file is marked "נבדק". A file with no message (not sent yet, or deleted) is shown alone as before.
- Checked locally (18080): the API (find, delete, 403 for a message without the file, 404 again, 401 anonymous) and the page in a real browser (whole message, button, question, delete, a file without a message). The waiting list itself was mocked, because `STRICT_UNTIL_REVIEWED` is off locally. Go tests not run (they need Redis on 6379).
- `9783429`: when the file index is off (as on the live site), the message texts are read in batches of 500 (one round trip each), not one by one; 8 ms locally.
- Deployed 2.12.2026 10:33 UTC (backend image only, `deploy-20261202`; rollback `bash /opt/thechannel/deploy/rollback.sh before-deploy-20261202 --apply`). The owner checked it on the live site: works.
