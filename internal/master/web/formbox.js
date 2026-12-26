// Encrypts a form with an account password before it is sent (see internal/formbox).
const b64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

export async function sealForm(form) {
  const res = await fetch('/api/ui/key', { headers: { 'X-Coremon': '1' }, credentials: 'same-origin', cache: 'no-store' });
  if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
  const { k, t } = await res.json();
  const ticket = b64(t);
  const S = crypto.subtle;
  const curve = { name: 'ECDH', namedCurve: 'P-256' };
  const to = await S.importKey('raw', b64(k), curve, false, []);
  const mine = await S.generateKey(curve, false, ['deriveBits']);
  const shared = new Uint8Array(await S.deriveBits({ name: 'ECDH', public: to }, mine.privateKey, 256));
  const key = await S.importKey('raw', await S.digest('SHA-256', join(shared, ticket)), 'AES-GCM', false, ['encrypt']);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const text = new TextEncoder().encode(JSON.stringify(form));
  // Spaces up to a fixed size hide how long the password is.
  const padded = new Uint8Array(Math.ceil(text.length / 512) * 512).fill(32);
  padded.set(text);
  const data = new Uint8Array(await S.encrypt({ name: 'AES-GCM', iv }, key, padded));
  const pub = new Uint8Array(await S.exportKey('raw', mine.publicKey));
  return { d: btoa(String.fromCharCode(...join(ticket, pub, iv, data))) };
}

function join(...parts) {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) { out.set(p, at); at += p.length; }
  return out;
}
