/**
 * Best-effort secret scrubbing before anything is indexed, exported, shown in
 * the dashboard, or written into another agent's session. This is a safety net,
 * not a guarantee — see docs/PRIVACY.md.
 */

export interface RedactionResult {
  text: string;
  hits: Record<string, number>;
}

interface Rule {
  name: string;
  re: RegExp;
  replacement?: string;
}

const RULES: Rule[] = [
  {
    name: "private_key",
    re: /-----BEGIN (?:RSA |EC |OPENSSH |DSA |PGP )?PRIVATE KEY-----[\s\S]*?-----END (?:RSA |EC |OPENSSH |DSA |PGP )?PRIVATE KEY-----/g,
    replacement: "[REDACTED:private-key]",
  },
  {
    name: "anthropic_key",
    re: /\bsk-ant-[A-Za-z0-9_-]{20,}\b/g,
  },
  {
    name: "openai_key",
    re: /\bsk-(?:proj-|svcacct-|admin-)?[A-Za-z0-9_-]{20,}\b/g,
  },
  {
    name: "github_token",
    re: /\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b/g,
  },
  {
    name: "aws_key",
    re: /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/g,
  },
  {
    name: "slack_token",
    re: /\bxox[baprs]-[A-Za-z0-9-]{10,}\b/g,
  },
  {
    name: "google_key",
    re: /\bAIza[0-9A-Za-z_-]{30,}\b/g,
  },
  {
    name: "jwt",
    re: /\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b/g,
  },
  {
    name: "bearer",
    re: /\bBearer\s+[A-Za-z0-9\-._~+/]{16,}=*/gi,
  },
  {
    name: "url_credentials",
    re: /\b([a-z][a-z0-9+.-]*:\/\/[^\s:/@]+):([^\s@/]{4,})@/gi,
    replacement: "$1:[REDACTED:url-password]@",
  },
  {
    name: "assignment",
    re: /\b(api[_-]?key|access[_-]?token|auth[_-]?token|secret|client[_-]?secret|password|passwd|pwd)\b(\s*[:=]\s*)(["']?)([A-Za-z0-9\-._~+/]{12,})\3/gi,
    replacement: "$1$2$3[REDACTED:secret]$3",
  },
];

const PLACEHOLDER = /\[REDACTED:[a-z-]+\]/i;

export function redactText(input: string): RedactionResult {
  const hits: Record<string, number> = {};
  let text = input;
  for (const rule of RULES) {
    rule.re.lastIndex = 0;
    text = text.replace(rule.re, (match, ...groups) => {
      hits[rule.name] = (hits[rule.name] ?? 0) + 1;
      if (!rule.replacement) return `[REDACTED:${rule.name.replace(/_/g, "-")}]`;
      // Support $1-style backreferences in the replacement template.
      return rule.replacement.replace(/\$(\d)/g, (_, i) => String(groups[Number(i) - 1] ?? ""));
    });
  }
  return { text, hits };
}

export function redactDeep<T>(value: T): { value: T; hits: Record<string, number> } {
  const hits: Record<string, number> = {};
  const walk = (v: unknown): unknown => {
    if (typeof v === "string") {
      if (PLACEHOLDER.test(v)) return v;
      const r = redactText(v);
      for (const [k, n] of Object.entries(r.hits)) hits[k] = (hits[k] ?? 0) + n;
      return r.text;
    }
    if (Array.isArray(v)) return v.map(walk);
    if (v && typeof v === "object") {
      const out: Record<string, unknown> = {};
      for (const [k, item] of Object.entries(v as Record<string, unknown>)) {
        out[k] = walk(item);
      }
      return out;
    }
    return v;
  };
  return { value: walk(value) as T, hits };
}

export function mergeHits(target: Record<string, number>, add: Record<string, number>) {
  for (const [k, n] of Object.entries(add)) target[k] = (target[k] ?? 0) + n;
}
