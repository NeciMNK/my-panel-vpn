// A deliberately small Markdown subset for the admin-written subscription guide:
// it builds a tree React renders as text, so no admin input ever reaches innerHTML.

export type GuideInline =
  | { type: 'text'; text: string }
  | { type: 'code'; text: string }
  | { type: 'strong'; children: GuideInline[] }
  | { type: 'em'; children: GuideInline[] }
  | { type: 'link'; href: string; children: GuideInline[] };

export type GuideBlock =
  | { type: 'heading'; level: 1 | 2 | 3 | 4; children: GuideInline[] }
  | { type: 'paragraph'; children: GuideInline[] }
  | { type: 'list'; ordered: boolean; items: GuideInline[][] }
  | { type: 'code'; text: string };

const UNSAFE_SCHEME = /^\s*(javascript|data|vbscript|file):/i;
const HAS_SCHEME = /^[a-z][a-z0-9+.-]*:/i;

// App deeplinks (happ://, v2raytun://) are the point of a guide, so any scheme
// passes except the ones that run code; relative links are dropped.
export function safeGuideHref(href: string): string | null {
  const value = href.trim();
  if (!HAS_SCHEME.test(value) || UNSAFE_SCHEME.test(value)) return null;
  return value;
}

const INLINE = /`([^`]+)`|\*\*(.+?)\*\*|\*([^*\s][^*]*?)\*|\[([^\]]+)\]\(([^)\s]+)\)/;

export function parseGuideInline(source: string): GuideInline[] {
  const out: GuideInline[] = [];
  let rest = source;
  while (rest) {
    const match = INLINE.exec(rest);
    if (!match) {
      out.push({ type: 'text', text: rest });
      break;
    }
    if (match.index > 0) out.push({ type: 'text', text: rest.slice(0, match.index) });
    const [whole, code, strong, em, linkText, href] = match;
    if (code !== undefined) out.push({ type: 'code', text: code });
    else if (strong !== undefined) out.push({ type: 'strong', children: parseGuideInline(strong) });
    else if (em !== undefined) out.push({ type: 'em', children: parseGuideInline(em) });
    else {
      const safe = safeGuideHref(href);
      const children = parseGuideInline(linkText);
      out.push(safe ? { type: 'link', href: safe, children } : { type: 'text', text: linkText });
    }
    rest = rest.slice(match.index + whole.length);
  }
  return out;
}

const HEADING = /^(#{1,4})\s+(.*)$/;
const BULLET = /^\s*[-*+]\s+(.*)$/;
const NUMBERED = /^\s*\d+[.)]\s+(.*)$/;
const FENCE = /^\s*```/;

export function parseGuide(source: string): GuideBlock[] {
  const lines = source.replace(/\r\n?/g, '\n').split('\n');
  const blocks: GuideBlock[] = [];
  let paragraph: string[] = [];
  const flush = () => {
    if (paragraph.length) {
      blocks.push({ type: 'paragraph', children: parseGuideInline(paragraph.join(' ')) });
      paragraph = [];
    }
  };

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (FENCE.test(line)) {
      flush();
      const code: string[] = [];
      for (i++; i < lines.length && !FENCE.test(lines[i]); i++) code.push(lines[i]);
      blocks.push({ type: 'code', text: code.join('\n') });
      continue;
    }
    if (!line.trim()) {
      flush();
      continue;
    }
    const heading = HEADING.exec(line);
    if (heading) {
      flush();
      const level = heading[1].length as 1 | 2 | 3 | 4;
      blocks.push({ type: 'heading', level, children: parseGuideInline(heading[2].trim()) });
      continue;
    }
    const bullet = BULLET.exec(line);
    const numbered = bullet ? null : NUMBERED.exec(line);
    if (bullet || numbered) {
      flush();
      const ordered = !bullet;
      const item = parseGuideInline(((bullet ?? numbered) as RegExpExecArray)[1].trim());
      const last = blocks[blocks.length - 1];
      if (last?.type === 'list' && last.ordered === ordered) last.items.push(item);
      else blocks.push({ type: 'list', ordered, items: [item] });
      continue;
    }
    paragraph.push(line.trim());
  }
  flush();
  return blocks;
}
