const CP866_UNICODE_TO_BYTE: Record<number, number> = {};

for (let i = 0; i < 16; i++) CP866_UNICODE_TO_BYTE[0x410 + i] = 0x80 + i; // А-П
for (let i = 0; i < 16; i++) CP866_UNICODE_TO_BYTE[0x420 + i] = 0x90 + i; // Р-Я
for (let i = 0; i < 16; i++) CP866_UNICODE_TO_BYTE[0x430 + i] = 0xa0 + i; // а-п
for (let i = 0; i < 16; i++) CP866_UNICODE_TO_BYTE[0x440 + i] = 0xe0 + i; // р-я

const CP866_BOX: Array<[number, number]> = [
  [0x2591, 0xb0], [0x2592, 0xb1], [0x2593, 0xb2], [0x2502, 0xb3], [0x2524, 0xb4],
  [0x2561, 0xb5], [0x2562, 0xb6], [0x2556, 0xb7], [0x2555, 0xb8], [0x2563, 0xb9],
  [0x2551, 0xba], [0x2557, 0xbb], [0x255d, 0xbc], [0x255c, 0xbd], [0x255b, 0xbe],
  [0x2510, 0xbf], [0x2514, 0xc0], [0x2534, 0xc1], [0x252c, 0xc2], [0x251c, 0xc3],
  [0x2500, 0xc4], [0x253c, 0xc5], [0x255e, 0xc6], [0x255f, 0xc7], [0x255a, 0xc8],
  [0x2554, 0xc9], [0x2569, 0xca], [0x2566, 0xcb], [0x2560, 0xcc], [0x2550, 0xcd],
  [0x256c, 0xce], [0x2567, 0xcf], [0x2568, 0xd0], [0x2564, 0xd1], [0x2565, 0xd2],
  [0x2559, 0xd3], [0x2558, 0xd4], [0x2552, 0xd5], [0x2553, 0xd6], [0x256b, 0xd7],
  [0x256a, 0xd8], [0x2518, 0xd9], [0x250c, 0xda], [0x2588, 0xdb], [0x2584, 0xdc],
  [0x258c, 0xdd], [0x2590, 0xde], [0x2580, 0xdf],
];

const CP866_SPECIAL: Array<[number, number]> = [
  [0x451, 0xf0], [0x453, 0xf1], [0x454, 0xf2], [0x457, 0xf3], [0x459, 0xf4],
  [0x45b, 0xf5], [0x45e, 0xf6], [0xb0, 0xf7], [0x2219, 0xf8], [0xb7, 0xf9],
  [0x221a, 0xfa], [0x2116, 0xfb], [0xa4, 0xfc], [0x25a0, 0xfd], [0xa0, 0xfe],
  [0x2020, 0xff],
];

for (const [u, b] of [...CP866_BOX, ...CP866_SPECIAL]) CP866_UNICODE_TO_BYTE[u] = b;

function cp1251Bytes(s: string): Uint8Array {
  return Uint8Array.from([...s].map((c) => c.charCodeAt(0) & 0xff));
}

function cp866Bytes(s: string): Uint8Array {
  const out: number[] = [];
  for (const ch of s) {
    const c = ch.codePointAt(0)!;
    out.push(CP866_UNICODE_TO_BYTE[c] ?? (c & 0xff));
  }
  return Uint8Array.from(out);
}

function tryDecodeUtf8(bytes: Uint8Array): string | null {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return null;
  }
}

function looksSuspicious(s: string): boolean {
  for (const ch of s) {
    const c = ch.codePointAt(0)!;
    if (c >= 0x2500 && c <= 0x25ff) return true; // box-drawing (CP866 mojibake)
    if (c >= 0x00c0 && c <= 0x00ff) return true; // ÐÑ (CP1251 mojibake)
    if (c >= 0x0400 && c <= 0x04ff) return true; // кириллица («тАУ» и т.п.)
  }
  return false;
}

function isPlausible(s: string): boolean {
  if (!s || s.includes("\uFFFD")) return false;
  for (const ch of s) {
    const c = ch.codePointAt(0)!;
    if (c < 0x20 && c !== 0x09 && c !== 0x0a && c !== 0x0d) return false;
  }
  return /[^\x00-\x7F]/.test(s);
}

export function fixMojibake(s: string): string {
  if (!s || s.length < 2) return s;
  if (!looksSuspicious(s)) return s;

  const candidates = [
    tryDecodeUtf8(cp1251Bytes(s)),
    tryDecodeUtf8(cp866Bytes(s)),
  ];

  for (const cand of candidates) {
    if (cand && cand !== s && isPlausible(cand)) return cand;
  }
  return s;
}
