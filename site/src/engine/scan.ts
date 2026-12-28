// Copied from compose-city/src/lib: kagectl's scan and fix, in the browser.
import { parseCompose } from './compose';
import { defaultRules, evaluate, score, type RuleSet } from './rules';
import type { Report } from './types';

export interface ScanResult extends Report {
  error?: string;
}

/** Everything kagectl scan --file does, in the browser. */
export function scan(text: string, set: RuleSet = defaultRules): ScanResult {
  const { services, error } = parseCompose(text);
  if (error) return { services: [], findings: [], score: 0, grade: '', warnings: [], error };
  const findings = evaluate(services, set);
  const warnings = services.flatMap((s) => s.unparsed.map((u) => `${s.name}: could not read ${u}`));
  return { services, findings, warnings, ...score(findings, set) };
}
