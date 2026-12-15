// SPDX-License-Identifier: GPL-3.0-or-later
import { requestedPath } from './requestedPath';

const key = 'dagu.oidc.return';
export function shouldRedirect(query: URLSearchParams, hash: string) {
  return (
    !query.has('error') &&
    !query.has('logged-out') &&
    !new URLSearchParams(hash.slice(1)).has('token')
  );
}

function pending() {
  try {
    return JSON.parse(sessionStorage.getItem(key) || 'null');
  } catch {
    return null;
  }
}

export function beginOIDC(state: unknown, manual = false) {
  const last = pending();
  if (!manual && last?.time > Date.now() - 60000) return false;
  const url = new URL(requestedPath(state), window.location.origin);
  const from = { pathname: url.pathname, search: url.search, hash: url.hash };
  try {
    sessionStorage.setItem(key, JSON.stringify({ time: Date.now(), from }));
    return true;
  } catch {
    return false;
  }
}

export function finishOIDC() {
  const last = pending();
  if (!last || !(last.time > Date.now() - 900000)) return '/';
  // Keep the retry guard until the callback token has been validated.
  try {
    sessionStorage.setItem(key, JSON.stringify({ ...last, time: Date.now() }));
  } catch {
    return '/';
  }
  return requestedPath(last);
}
