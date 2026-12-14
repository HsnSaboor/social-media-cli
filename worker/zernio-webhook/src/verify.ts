// Verification for Zernio v2 webhooks, which follow the Standard Webhooks spec:
// webhook-signature: v1,<base64 HMAC-SHA256(secret, id + "." + timestamp + "." + body)>
// with the secret stored as "whsec_<base64>".

export interface VerifyResult {
  ok: boolean;
  reason?: "missing_headers" | "bad_timestamp" | "stale_timestamp" | "bad_signature" | "bad_secret";
}

const encoder = new TextEncoder();

function decodeBase64(value: string): Uint8Array | null {
  try {
    const binary = atob(value);
    const out = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i);
    return out;
  } catch {
    return null;
  }
}

export function parseSecret(raw: string): Uint8Array | null {
  const trimmed = raw.trim();
  const body = trimmed.startsWith("whsec_") ? trimmed.slice("whsec_".length) : trimmed;
  const decoded = decodeBase64(body);
  return decoded && decoded.length > 0 ? decoded : null;
}

function constantTimeEqual(a: string, b: string): boolean {
  if (a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}

export async function verify(
  secret: Uint8Array,
  headers: Headers,
  body: ArrayBuffer,
  toleranceSeconds = 300,
  nowSeconds = Math.floor(Date.now() / 1000),
): Promise<VerifyResult> {
  const id = headers.get("webhook-id");
  const timestamp = headers.get("webhook-timestamp");
  const signature = headers.get("webhook-signature");
  if (!id || !timestamp || !signature) return { ok: false, reason: "missing_headers" };

  const ts = Number(timestamp);
  if (!Number.isFinite(ts)) return { ok: false, reason: "bad_timestamp" };
  if (Math.abs(nowSeconds - ts) > toleranceSeconds) return { ok: false, reason: "stale_timestamp" };

  const key = await crypto.subtle.importKey("raw", secret, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const signed = new Uint8Array([...encoder.encode(`${id}.${timestamp}.`), ...new Uint8Array(body)]);
  const digest = new Uint8Array(await crypto.subtle.sign("HMAC", key, signed));
  let binary = "";
  for (const byte of digest) binary += String.fromCharCode(byte);
  const expected = `v1,${btoa(binary)}`;

  for (const candidate of signature.split(" ")) {
    if (constantTimeEqual(candidate, expected)) return { ok: true };
  }
  return { ok: false, reason: "bad_signature" };
}
