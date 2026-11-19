// Private attachments of personal conversations (contacts, reports and their replies).
// The server keeps them private (uploader, staff and the conversation's owner only), so the links are /api/my/files/<id>.

export type PrivateFileKind = 'image' | 'video' | 'audio' | 'file';

export interface PrivateFile {
  id: string;
  name: string;
  mime: string;
  kind: PrivateFileKind;
  url: string;
}

/** The text that is saved in the conversation for an uploaded file (the same embed form the channel uses). */
export function fileEmbed(f: PrivateFile): string {
  switch (f.kind) {
    case 'image': return `[image-embedded#](${f.url})`;
    case 'video': return `[video-embedded#](${f.url})`;
    case 'audio': return `[audio-embedded#](${f.url})`;
    default: return `[${f.name}](${f.url})`;
  }
}

export type ThreadPart =
  | { kind: 'text'; text: string }
  | { kind: PrivateFileKind; url: string; name: string };

// Only links to /api/my/files/<32 hex> are turned into files; any other link stays plain text (no outside links, no HTML).
const embedRe = /\[(image|video|audio)-embedded#\]\((\/api\/my\/files\/[0-9a-f]{32})\)|\[([^\]\n]+)\]\((\/api\/my\/files\/[0-9a-f]{32})\)/g;

/** Splits a conversation text into plain text and file parts, in order. */
export function threadParts(text: string): ThreadPart[] {
  const parts: ThreadPart[] = [];
  let last = 0;
  for (const m of text.matchAll(embedRe)) {
    const at = m.index ?? 0;
    if (at > last) parts.push({ kind: 'text', text: text.slice(last, at) });
    if (m[1]) {
      parts.push({ kind: m[1] as PrivateFileKind, url: m[2], name: '' });
    } else {
      parts.push({ kind: 'file', url: m[4], name: m[3] });
    }
    last = at + m[0].length;
  }
  if (last < text.length) parts.push({ kind: 'text', text: text.slice(last) });
  return parts
    .map((p): ThreadPart => (p.kind === 'text' ? { kind: 'text', text: p.text.trim() } : p))
    .filter(p => p.kind !== 'text' || p.text.length > 0);
}

const previewLabel: Record<PrivateFileKind, string> = { image: 'תמונה מצורפת', video: 'סרטון מצורף', audio: 'הקלטה מצורפת', file: 'קובץ מצורף' };

/** One line for a list: the text, with each attached file shown by a short label instead of its link. */
export function previewText(text: string): string {
  return threadParts(text || '')
    .map(p => (p.kind === 'text' ? p.text : `(${p.kind === 'file' && p.name ? p.name : previewLabel[p.kind]})`))
    .join(' ')
    .replace(/\s+/g, ' ')
    .trim();
}
