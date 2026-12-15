// @vitest-environment jsdom
import { expect, it } from 'vitest';
import { beginOIDC, finishOIDC, shouldRedirect } from '../oidcRedirect';

it('returns to a deep link and stops repeated redirects', () => {
  expect(shouldRedirect(new URLSearchParams(), '')).toBe(true);
  expect(
    beginOIDC({
      from: { pathname: '/dags/run', search: '?tab=x', hash: '#logs' },
    })
  ).toBe(true);
  expect(finishOIDC()).toBe('/dags/run?tab=x#logs');
  expect(beginOIDC(null)).toBe(false);
  expect(beginOIDC({ from: { pathname: '//other.example' } }, true)).toBe(true);
  expect(finishOIDC()).toBe('/');
});
it('leaves errors, logout and callbacks alone', () => {
  for (const q of ['error=denied', 'logged-out=1'])
    expect(shouldRedirect(new URLSearchParams(q), '')).toBe(false);
  expect(shouldRedirect(new URLSearchParams(), '#token=x')).toBe(false);
});
