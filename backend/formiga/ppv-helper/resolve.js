#!/usr/bin/env node
// resolve.js — ppv.st embed m3u8 resolver (headless browser).
//
// ppv.st's live events don't carry their m3u8 in the API: each event's iframe
// (https://<embed-host>/embed/<uri_name>) loads a packed JS+WASM runtime that
// POSTs to <embed-host>/fetch, decodes an obfuscated reply, and asks the browser
// to GET a signed, time-boxed indianservers.st playlist. The token is unforgeable
// and only the page's own runtime can produce it, so instead of reversing the
// obfuscator we just let a real browser do it and intercept the request it makes.
//
// Usage:
//   node resolve.js <uri_name>
//   PPV_EMBED_HOST=taifood-blog.asia PPV_CHROME=/path/to/chrome \
//     node resolve.js cfb/2026-11-14/bay-byu
//
// Env:
//   PPV_EMBED_HOST    embed host (default taifood-blog.asia)
//   PPV_CHROME        Chrome/Chromium executable (default: puppeteer's, or a
//                     system Chrome found via common paths / PUPPETEER_EXECUTABLE_PATH)
//   PPV_UA            browser User-Agent (default: the captured Chrome/157 UA)
//   PPV_TIMEOUT_MS    how long to wait for the m3u8 request (default 30000)
//
// Output (stdout, one JSON object on success; stderr + nonzero on failure):
//   {
//     "m3u8":      "https://<host>.indianservers.st/secure/<tok>/<start>/<end>/<tag>/index.m3u8",
//     "host":      "vishnu.indianservers.st",
//     "embedHost": "taifood-blog.asia",
//     "tag":       "NFLN",
//     "headers":   { "Origin": "https://taifood-blog.asia", "User-Agent": "...", ... }
//   }
// The caller (the Go ppv task) replays `headers` when it fetches the m3u8, so the
// indianservers host sees the same request the browser made.

'use strict';

const puppeteer = require('puppeteer-core');

const uri = process.argv[2];
const embedHost = process.env.PPV_EMBED_HOST || 'taifood-blog.asia';
const timeoutMs = parseInt(process.env.PPV_TIMEOUT_MS || '30000', 10);
const userAgent = process.env.PPV_UA ||
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36';

// The request we care about: an indianservers.st .m3u8 the page itself makes.
// We prefer the master (…/index.m3u8); fall back to the first .m3u8 we see.
const M3U8_RE = /\.m3u8(\?|$)/i;

function emit(o) {
  process.stdout.write(JSON.stringify(o));
}

async function main() {
  if (!uri) {
    console.error('usage: resolve.js <uri_name>');
    process.exit(2);
  }

  const executablePath =
    process.env.PPV_CHROME ||
    process.env.PUPPETEER_EXECUTABLE_PATH ||
    findSystemChrome();
  if (!executablePath) {
    console.error('no Chrome found: set PPV_CHROME (or PUPPETEER_EXECUTABLE_PATH)');
    process.exit(3);
  }

  const browser = await puppeteer.launch({
    executablePath,
    headless: 'new',
    // The embed cert is non-standards-compliant; anti-automation flags too.
    args: [
      '--no-sandbox',
      '--disable-setuid-sandbox',
      '--ignore-certificate-errors',
      '--disable-blink-features=AutomationControlled',
      '--window-size=1280,720',
    ],
    defaultViewport: { width: 1280, height: 720 },
  });

  let result = null;
  try {
    const page = await browser.newPage();
    await page.setUserAgent(userAgent);

    page.on('request', (req) => {
      if (result) return; // keep the first
      const u = req.url();
      if (!/indianservers\.st/i.test(u) || !M3U8_RE.test(u)) return;
      const tag = (u.match(/\/([A-Za-z0-9]{2,12})\/index\.m3u8/) || [])[1] ||
                  (u.match(/\/([A-Za-z0-9]{2,12})\/tracks-/) || [])[1] || '';
      result = {
        m3u8: u,
        host: safeHost(u),
        embedHost,
        tag,
        headers: pickHeaders(req.headers()),
      };
    });

    const url = `https://${embedHost}/embed/${encodeURIComponent(uri)}`;
    await page.goto(url, { waitUntil: 'domcontentloaded', timeout: timeoutMs }).catch(() => {});

    // The m3u8 request fires from the player's own JS after the page is up;
    // poll briefly rather than relying on networkidle (the player keeps a
    // long-lived connection open, so idle may never come).
    const deadline = Date.now() + timeoutMs;
    while (!result && Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 200));
    }
  } finally {
    await browser.close().catch(() => {});
  }

  if (!result) {
    console.error(`no indianservers m3u8 captured for uri=${uri} on ${embedHost}`);
    process.exit(1);
  }
  emit(result);
}

// pickHeaders keeps only the headers the proxy must replay. We drop connection
// management + framing headers (Host, Connection, content-length, accept-encoding)
// because Go's http client owns those; a gzip accept-encoding would also corrupt
// checkStream's plaintext parsing. Origin/Referer/UA + any auth-ish tokens stay.
function pickHeaders(h) {
  const want = ['origin', 'referer', 'user-agent', 'indians', 'x-cid', 'accept', 'cookie'];
  const out = {};
  for (const k of want) {
    if (h[k] !== undefined) out[k] = h[k];
  }
  return out;
}

function safeHost(u) {
  try { return new URL(u).hostname; } catch { return ''; }
}

// Best-effort discovery of a system Chrome/Chromium for headless servers.
function findSystemChrome() {
  const candidates = [
    '/usr/bin/google-chrome',
    '/usr/bin/google-chrome-stable',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
    process.env.HOME + '/.cache/puppeteer/chrome/chrome',
  ];
  const fs = require('fs');
  for (const c of candidates) {
    try { if (fs.existsSync(c)) return c; } catch { /* ignore */ }
  }
  return undefined;
}

main().catch((e) => {
  console.error('fatal: ' + (e && e.message ? e.message : e));
  process.exit(1);
});
