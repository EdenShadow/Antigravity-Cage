// Login links a terminal may hand to the private workbench browser instead of
// opening a stray tab. Both flows print a URL and then wait for a code, so the
// page has to run in the guest browser where the redirect lands.
export const antigravityOAuthClientID =
  "1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com";
export const antigravityOAuthRedirect = "https://antigravity.google/oauth-callback";

const claudeHosts = new Set([
  "claude.ai", "claude.com", "console.anthropic.com", "platform.claude.com", "platform.anthropic.com",
]);
const claudePaths = new Set(["/oauth/authorize", "/cai/oauth/authorize"]);
// Google serves the Antigravity consent screen from either authorize path.
const googlePaths = new Set(["/o/oauth2/auth", "/o/oauth2/v2/auth"]);

const trimPath = (path) => (path.endsWith("/") ? path.slice(0, -1) : path);

export function isLoginLink(uri) {
  if (typeof uri !== "string" || uri.length === 0 || uri.length > 8192 || /\s/.test(uri)) return false;
  let parsed;
  try {
    parsed = new URL(uri);
  } catch {
    return false;
  }
  if (parsed.protocol !== "https:" || parsed.username || parsed.password) return false;
  const host = parsed.hostname.toLowerCase();
  const path = trimPath(parsed.pathname);
  if (claudeHosts.has(host)) return claudePaths.has(path) && parsed.search.length > 1;
  if (host !== "accounts.google.com" || !googlePaths.has(path)) return false;
  // Only Antigravity's own client may use the private login tab.
  return parsed.searchParams.get("client_id") === antigravityOAuthClientID &&
    parsed.searchParams.get("redirect_uri") === antigravityOAuthRedirect;
}
