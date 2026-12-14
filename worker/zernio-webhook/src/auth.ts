// Constant-time bearer check for the pull/ack endpoints.

export function bearer(request: Request): string {
  const header = request.headers.get("Authorization") ?? "";
  const prefix = "bearer ";
  if (header.length <= prefix.length || header.slice(0, prefix.length).toLowerCase() !== prefix) return "";
  return header.slice(prefix.length).trim();
}

export function constantTimeEqual(a: string, b: string): boolean {
  if (a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}

export function authorized(request: Request, password: string): boolean {
  const token = bearer(request);
  return token !== "" && password !== "" && constantTimeEqual(token, password);
}
