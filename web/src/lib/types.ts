export const categories = [
  "identity",
  "permission",
  "component",
  "network",
  "storage",
  "crypto",
  "sensor",
  "third_party",
  "native",
  "behavior",
  "risk",
  "system_api",
  "signature",
  "persistence",
  "install_script",
  "packer",
] as const;

export type Category = (typeof categories)[number];

export type Confidence = "observed" | "inferred" | "speculative";

export type JobStatus =
  | "queued"
  | "running"
  | "completed"
  | "failed"
  | "budget_exceeded"
  | "step_limit"
  | "token_limit"
  | "timeout";

export type OriginKind = "class" | "file" | "function" | "check" | "other";

export interface Origin {
  kind: OriginKind;
  key: string;
}

export interface Evidence {
  source: string;
  detail?: string;
  origin?: Origin;
}

export interface Finding {
  seq: number;
  category: Category;
  label: string;
  summary: string;
  evidence: Evidence[];
  confidence: Confidence;
  time: string;
}

export interface Lens {
  title: string;
  body: string;
}

export type LimitationKind = "packed" | "obfuscated" | "encrypted" | "incomplete";

export interface Limitation {
  kind: string;
  detail: string;
}

export interface StoryCitation {
  findings: number[];
  confidence: Confidence;
}

export interface StoryItem extends StoryCitation {
  title: string;
  body: string;
  undisclosed?: boolean;
}

export interface StoryKnow extends StoryCitation {
  subject: string;
  data: string;
  holder: string;
}

export interface Story {
  headline: string;
  features?: StoryItem[];
  secrets?: StoryItem[];
  steps?: StoryItem[];
  knows?: StoryKnow[];
}

export interface Overview {
  app_name: string;
  headline: string;
  structure: Lens;
  connections: Lens;
  permissions: Lens;
  lessons: Lens;
  limitations?: Limitation[];
  story?: Story;
}

export interface Endpoint {
  host: string;
  kind: "domain" | "ip";
  private?: boolean;
  operator?: string;
  schemes?: string[];
  ports?: number[];
  confidence: Confidence;
  findings: number[];
}

export interface JobUpload {
  sha256: string;
  filename?: string;
  expires_at?: string;
  kind: string;
  size: number;
}

export type PlatformState = "paused" | "offline";

export function platformStateOf(value: unknown): PlatformState | undefined {
  return value === "paused" || value === "offline" ? value : undefined;
}

export interface Job {
  id: string;
  mine: boolean;
  taken_down: boolean;
  key_source?: "platform" | "user";
  upload: JobUpload;
  status: JobStatus;
  queue_position: number;
  wait_seconds?: number;
  own_key_wait_seconds?: number;
  platform_state?: PlatformState;
  expected?: ExpectedRange;
  ahead?: AheadTask[];
  app?: AppIdentity;
  error?: string;
  report?: string;
  steps: number;
  spent_usd: number;
  created_at: string;
  started_at?: string;
  finished_at?: string;
  redactions: number;
  overview?: Overview;
  findings: Finding[];
  endpoints?: Endpoint[];
}

export interface Listing {
  id: string;
  status: JobStatus;
  app_name?: string;
  headline?: string;
  kind: string;
  size: number;
  categories: Category[];
  created_at: string;
  finished_at?: string;
  error?: string;
  taken_down?: boolean;
  limited?: boolean;
  origins?: number;
  inferred?: number;
  app_id?: string;
  version?: string;
  build?: string;
}

export interface AppIdentity {
  id: string;
  platform: string;
  identifier: string;
  verified: boolean;
  signer?: string;
  team?: string;
  version?: string;
  build?: string;
}

export interface AppSummary extends AppIdentity {
  versions: number;
  latest_at: string;
}

export interface AppCard extends AppSummary {
  latest?: Listing;
}

export interface AppDetail extends AppSummary {
  releases: Listing[];
  others: AppSummary[];
}

export interface Facets {
  total: number;
  kinds: Record<string, number>;
  has: Record<string, number>;
}

export interface ActivityEvent {
  tool: string;
  symbol?: string;
  in_flight: boolean;
  calls: number;
}

export interface ExpectedRange {
  low: number;
  high: number;
  measured: boolean;
}

export interface AheadTask {
  kind: string;
  low: number;
  high: number;
  running: boolean;
  overdue: boolean;
}

export interface StatusEvent {
  status: JobStatus;
  queue_position: number;
  wait_seconds?: number;
  expected?: ExpectedRange;
  ahead?: AheadTask[];
  steps: number;
  spent_usd: number;
  error?: string;
  platform_state?: PlatformState;
}

export function isTerminal(status: JobStatus): boolean {
  return status !== "queued" && status !== "running";
}
