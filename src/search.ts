import type { SearchHit, SessionMeta } from "./types.js";
import { truncate } from "./util.js";

const STOPWORDS = new Set([
  "the", "a", "an", "and", "or", "of", "to", "in", "on", "for", "with", "is",
  "are", "was", "were", "be", "been", "it", "this", "that", "i", "we", "you",
  "my", "our", "your", "as", "at", "by", "from", "not", "no", "do", "did",
  "can", "could", "would", "should", "will", "just", "about", "into", "how",
  "what", "why", "when", "where", "which", "who", "there", "here",
]);

const CJK = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]+/gu;
const LATIN = /[a-z0-9][a-z0-9_.\-/]*/g;

export function tokenize(input: string): string[] {
  const text = input.normalize("NFKC").toLowerCase();
  const tokens: string[] = [];
  for (const m of text.matchAll(LATIN)) {
    const t = m[0].replace(/^[._/-]+|[._/-]+$/g, "");
    if (t.length >= 2 && !STOPWORDS.has(t)) tokens.push(t);
    for (const piece of t.split(/[._/-]+/)) {
      if (piece.length >= 3 && piece !== t) tokens.push(piece);
    }
  }
  for (const m of text.matchAll(CJK)) {
    const run = m[0];
    if (run.length <= 8) tokens.push(run);
    for (let i = 0; i < run.length; i++) {
      tokens.push(run[i]!);
      if (i + 1 < run.length) tokens.push(run.slice(i, i + 2));
    }
  }
  return tokens;
}

function countOccurrences(haystack: string, needle: string): number {
  if (!needle) return 0;
  let count = 0;
  let from = 0;
  while (true) {
    const idx = haystack.indexOf(needle, from);
    if (idx === -1) break;
    count++;
    from = idx + needle.length;
    if (count > 50) break;
  }
  return count;
}

export interface SearchFilters {
  agent?: string;
  project?: string;
  limit?: number;
  offset?: number;
}

export function searchSessions(
  records: SessionMeta[],
  query: string,
  filters: SearchFilters = {},
): SearchHit[] {
  const q = query.trim();
  let pool = records;
  if (filters.agent) pool = pool.filter((r) => r.agent === filters.agent);
  if (filters.project) {
    pool = pool.filter(
      (r) => r.project.path === filters.project || r.project.name === filters.project,
    );
  }
  if (!q) {
    return pool
      .slice()
      .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt))
      .slice(filters.offset ?? 0, (filters.offset ?? 0) + (filters.limit ?? 50))
      .map((session) => ({ session, score: 0, snippet: truncate(session.searchText, 150) }));
  }

  const tokens = [...new Set(tokenize(q))].slice(0, 16);
  const phrase = q.toLowerCase();
  const docs = pool.map((session) => {
    const title = session.title.toLowerCase();
    const text = session.searchText.toLowerCase();
    const hay = `${title}\n${text}`;
    const counts = new Map<string, number>();
    for (const token of tokens) {
      const n = countOccurrences(hay, token);
      if (n) counts.set(token, n);
    }
    return { session, title, text, counts, length: Math.max(40, hay.length) };
  });
  const avgLen = docs.reduce((n, d) => n + d.length, 0) / Math.max(1, docs.length);
  const docFreq = new Map<string, number>();
  for (const d of docs) {
    for (const token of d.counts.keys()) docFreq.set(token, (docFreq.get(token) ?? 0) + 1);
  }
  const N = Math.max(1, docs.length);
  const k1 = 1.35;
  const b = 0.72;

  const hits: SearchHit[] = [];
  for (const d of docs) {
    if (!d.counts.size) {
      if (phrase && d.title.includes(phrase)) {
        hits.push({ session: d.session, score: 1, snippet: d.session.title });
      }
      continue;
    }
    let score = 0;
    for (const [token, tf] of d.counts) {
      const df = docFreq.get(token) ?? 0;
      const idf = Math.log(1 + (N - df + 0.5) / (df + 0.5));
      const norm = tf * (k1 + 1) / (tf + k1 * (1 - b + b * (d.length / Math.max(1, avgLen))));
      score += idf * norm;
      if (d.title.includes(token)) score += idf * 1.8;
    }
    if (phrase && `${d.title}\n${d.text}`.includes(phrase)) score += 6;
    if (d.session.title.toLowerCase() === phrase) score += 10;
    const snippet = makeSnippet(d.session, tokens);
    hits.push({ session: d.session, score, snippet });
  }
  hits.sort((a, b2) => b2.score - a.score || b2.session.updatedAt.localeCompare(a.session.updatedAt));
  const offset = filters.offset ?? 0;
  return hits.slice(offset, offset + (filters.limit ?? 50));
}

function makeSnippet(session: SessionMeta, tokens: string[]): string {
  const text = session.searchText;
  const lower = text.toLowerCase();
  let best = -1;
  for (const token of tokens) {
    const idx = lower.indexOf(token);
    if (idx !== -1 && (best === -1 || idx < best)) best = idx;
  }
  if (best === -1) return truncate(text, 150);
  const start = Math.max(0, best - 55);
  const end = Math.min(text.length, best + 110);
  const prefix = start > 0 ? "…" : "";
  const suffix = end < text.length ? "…" : "";
  return `${prefix}${text.slice(start, end).replace(/\s+/g, " ").trim()}${suffix}`;
}
