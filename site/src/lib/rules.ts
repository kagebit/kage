// Reads kage's rules/rules.yaml at build time, the same file the Go binary embeds.
// The page's rule list comes only from here, so it cannot drift from the scanner.
import { parse } from 'yaml';

export type Severity = 'critical' | 'high' | 'medium' | 'low';
export const SEVERITIES: Severity[] = ['critical', 'high', 'medium', 'low'];
type Text = { en: string; es: string };

export interface Rule {
  id: string;
  severity: Severity;
  penalty: number;
  title: Text;
  why: Text;
  autofix: boolean;
}
export interface RuleSet { rules: Rule[]; penalties: Record<Severity, number>; start: number }

export function loadRules(yamlText: string): RuleSet {
  const doc = parse(yamlText) as {
    severities: Record<Severity, number>;
    scoring: { start: number };
    rules: { id: string; severity: Severity; title: Text; why: Text; autofix?: string }[];
  };
  if (!doc?.rules?.length) throw new Error('rules.yaml: no rules');
  const rules = doc.rules.map((r) => {
    if (!SEVERITIES.includes(r.severity)) throw new Error(`rules.yaml: ${r.id} has unknown severity ${r.severity}`);
    for (const k of ['title', 'why'] as const) {
      if (!r[k]?.en || !r[k]?.es) throw new Error(`rules.yaml: ${r.id} is missing ${k}.en or ${k}.es`);
    }
    return {
      id: r.id,
      severity: r.severity,
      penalty: doc.severities[r.severity],
      title: r.title,
      why: r.why,
      autofix: !!r.autofix && r.autofix !== 'none',
    };
  });
  return { rules: bySeverity(rules), penalties: doc.severities, start: doc.scoring.start };
}

/** Most severe first; within a severity, by rule number (R2 before R10). */
export function bySeverity(rules: Rule[]): Rule[] {
  const n = (id: string) => Number(id.slice(1));
  return [...rules].sort((a, b) => SEVERITIES.indexOf(a.severity) - SEVERITIES.indexOf(b.severity) || n(a.id) - n(b.id));
}
