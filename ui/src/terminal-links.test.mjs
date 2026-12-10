import assert from "node:assert/strict";
import test from "node:test";
import { antigravityOAuthClientID, isLoginLink } from "./terminal-login-link.mjs";
import { wrappedLink } from "./terminal-links.mjs";

const google = "https://accounts.google.com/o/oauth2/auth?access_type=offline" +
  `&client_id=${antigravityOAuthClientID}` +
  "&code_challenge=Vc6aUTSlCq27FI0foPb9bX0U-uMed3Z1e7RCE4tX_kg&code_challenge_method=S256" +
  "&prompt=consent&redirect_uri=https%3A%2F%2Fantigravity.google%2Foauth-callback" +
  "&response_type=code&scope=openid&state=QclczxJ3tD7vzYV9MIFZQg";

test("accepts the Antigravity consent link the CLI prints", () => {
  assert.equal(isLoginLink(google), true);
});

test("rejects a Google link for another client or redirect", () => {
  assert.equal(isLoginLink(google.replace(antigravityOAuthClientID, "someone-else.apps.googleusercontent.com")), false);
  assert.equal(isLoginLink(google.replace("https%3A%2F%2Fantigravity.google%2Foauth-callback", "https%3A%2F%2Fevil.example%2Fcb")), false);
  assert.equal(isLoginLink("http://accounts.google.com/o/oauth2/auth?client_id=x"), false);
  assert.equal(isLoginLink(`${google}\n`), false);
});

test("still accepts the Claude authorization links", () => {
  assert.equal(isLoginLink("https://claude.ai/oauth/authorize?client_id=abc&code_challenge=x"), true);
  assert.equal(isLoginLink("https://claude.ai/settings"), false);
});

// The rows below are the shape agy prints: the link is split at the window
// width, so every row is an ordinary buffer line.
const rows = (width) => {
  const out = [];
  for (let i = 0; i < google.length; i += width) out.push(google.slice(i, i + width));
  return out;
};

test("rebuilds the link from any row it was split across", () => {
  const lines = rows(120);
  assert.ok(lines.length > 1);
  lines.forEach((_, index) => assert.equal(wrappedLink(lines, index), google, `row ${index}`));
});

test("ignores rows that are not part of one login link", () => {
  const boxed = ["────────────────", ...rows(120), "────────────────"];
  assert.equal(wrappedLink(boxed, 0), null);
  assert.equal(wrappedLink([...rows(120)].slice(1), 0), null, "a fragment without the scheme is not a link");
  assert.equal(wrappedLink(["first line", "second line"], 0), null);
  assert.equal(wrappedLink(rows(120), -1), null);
  assert.equal(wrappedLink(rows(120), 99), null);
  // Two adjacent links must not merge into one.
  assert.equal(wrappedLink([google, google], 0), null);
});
