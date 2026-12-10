import assert from "node:assert/strict";
import test from "node:test";
import { joinWrappedURL } from "./terminal-copy.mjs";

// The Antigravity CLI prints its OAuth URL through a wrapping renderer; the
// breaks it inserts must not reach the address bar as spaces.
test("joins a link that the terminal wrapped", () => {
  const printed = "https://accounts.google.com/o/oauth2/auth?client_id=1071006060591-tmhss\r\n" +
    "in2h21lcre235vtolojh4g403ep.apps.googleusercontent.com&scope=https%3A%2F%2Fwww.g\r\n" +
    "oogleapis.com%2Fauth%2Fcloud-platform&state=abc";
  assert.equal(joinWrappedURL(printed),
    "https://accounts.google.com/o/oauth2/auth?client_id=1071006060591-tmhss" +
    "in2h21lcre235vtolojh4g403ep.apps.googleusercontent.com&scope=https%3A%2F%2Fwww.g" +
    "oogleapis.com%2Fauth%2Fcloud-platform&state=abc");
});

test("keeps CRLF trailing a link out of the copy", () => {
  assert.equal(joinWrappedURL("https://example.com/a\r\n\r\n"), "https://example.com/a");
});

test("leaves ordinary text and multi-line selections alone", () => {
  const prose = "Open the URL below in your browser:\r\nhttps://accounts.google.com/o/oauth2/auth?x=1";
  assert.equal(joinWrappedURL(prose), prose);
  assert.equal(joinWrappedURL("first line\r\nsecond line"), "first line\r\nsecond line");
  assert.equal(joinWrappedURL("https://example.com/a b"), "https://example.com/a b");
});

test("accepts http and a single unreachable line", () => {
  assert.equal(joinWrappedURL("http://example.com/x\r\ny"), "http://example.com/xy");
  assert.equal(joinWrappedURL("https://example.com/a"), "https://example.com/a");
  assert.equal(joinWrappedURL(""), "");
});
