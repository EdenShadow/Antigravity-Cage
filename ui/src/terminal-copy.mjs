// Terminals wrap a long printed link at the window width, so selecting it
// copies one line break per wrap. A browser turns those breaks into spaces:
// the Antigravity CLI's OAuth URL arrives with "%20%20" splitting client_id,
// prompt and scope, and Google answers 400 Bad Request.
//
// Only a selection that is nothing but a single http(s) URL is joined. Any
// other text, including a line of prose that happens to hold a link, is
// copied exactly as selected.
export function joinWrappedURL(text) {
  if (typeof text !== "string" || !/[\r\n]/.test(text)) return text;
  const trimmed = text.replace(/[\r\n]+$/, "");
  if (!/^https?:\/\//i.test(trimmed)) return text;
  const joined = trimmed.replace(/[\r\n]+/g, "");
  // A space of its own means this is not one wrapped link.
  if (/\s/.test(joined)) return text;
  return joined;
}
