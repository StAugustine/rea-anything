import type { StateCard } from "./state-card";

export interface RetryOffer {
  platform: boolean;
  kept: number;
  expiresAt?: number;
}

export function retryOffer(card: StateCard, mine: boolean, kept: number, expiresAt: string | undefined): RetryOffer | undefined {
  if (!mine || !(card.actions.includes("retry") || card.actions.includes("retry_key"))) return undefined;
  const at = Date.parse(expiresAt ?? "");
  return Number.isNaN(at) ? { platform: card.actions.includes("retry"), kept } : { platform: card.actions.includes("retry"), kept, expiresAt: at };
}

const minute = 60_000;

export function keptForText(leftMs: number): string {
  if (leftMs <= 0) return "";
  const minutes = Math.max(1, Math.floor(leftMs / minute));
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  if (hours === 0) return `${minutes} 分钟`;
  return rest === 0 ? `${hours} 小时` : `${hours} 小时 ${rest} 分`;
}

export function urgent(leftMs: number): boolean {
  return leftMs > 0 && leftMs < 60 * minute;
}
