import { isLoginLink } from "./terminal-login-link.mjs";

// xterm marks rows the terminal itself wrapped, and its linkifier joins only
// those. The Antigravity CLI prints its login link with explicit line breaks,
// so each row is an ordinary line and the link is split into fragments. Read
// the surrounding rows, rebuild the candidate and accept it only when the whole
// thing is one login URL.
const MAX_ROWS = 40;
const printable = /^[\x21-\x7e]+$/;

export function wrappedLink(lines, index) {
  if (!Array.isArray(lines) || !Number.isInteger(index) || index < 0 || index >= lines.length) return null;
  const fragment = (row) => typeof row === "string" && row.length > 0 && printable.test(row);
  if (!fragment(lines[index])) return null;
  let start = index;
  while (start > 0 && fragment(lines[start - 1]) && index - start < MAX_ROWS) start--;
  let end = index;
  while (end + 1 < lines.length && fragment(lines[end + 1]) && end - index < MAX_ROWS) end++;
  const joined = lines.slice(start, end + 1).join("");
  // Two links on adjacent rows would rebuild into one impossible URL.
  if (joined.split("://").length !== 2) return null;
  return isLoginLink(joined) ? joined : null;
}
