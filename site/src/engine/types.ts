// Copied from compose-city/src/lib: kagectl's scan and fix, in the browser.
// Mirrors kage's internal/model. Field meanings are kage's; see ../kage/internal/model/model.go.

export type Source = 'compose' | 'runtime';
export type Exposure = 'loopback' | 'specific' | 'all';

export interface Port {
  hostIP: string;
  hostPort: number; // 0 = chosen by Docker
  containerPort: number;
  proto: string;
  exposure: Exposure;
  /** Source text of a short-syntax entry and its offsets in the file, for the fix. */
  raw?: string;
  range?: [number, number];
}

export interface Mount {
  source: string;
  target: string;
  readOnly: boolean;
}

/** Never carries the value: only what the rules need to know about it. */
export interface EnvVar {
  key: string;
  hasValue: boolean;
  reference: boolean;
  /** 0/1, true/false, yes/no or on/off: a setting, not a secret. */
  switch: boolean;
}

export interface Service {
  name: string;
  source: Source;
  image: string;
  build: boolean;
  ports: Port[];
  mounts: Mount[];
  env: EnvVar[];
  privileged: boolean;
  networkMode: string;
  memoryLimit: number;
  hasHealthcheck: boolean;
  restartPolicy: string;
  /** Entries kage could not read (a port set by a variable, a malformed env line). Shown, never guessed. */
  unparsed: string[];
}

export interface Finding {
  ruleID: string;
  severity: string;
  service: string;
  source: Source;
  port?: Port;
  vars: Record<string, string>;
  autofix: string;
  allowed: boolean;
}

export interface Report {
  services: Service[];
  findings: Finding[];
  score: number;
  grade: string;
  warnings: string[];
}
