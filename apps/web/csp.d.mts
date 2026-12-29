export function buildCsp(options?: { dev?: boolean; analyticsOrigin?: string }): string;
export function cspHeader(mode: string | undefined, dev?: boolean, analyticsOrigin?: string): { key: string; value: string } | null;
