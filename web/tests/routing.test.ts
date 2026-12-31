import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  hasNonEmptyResetToken,
  homePathForRole,
  resolveGuestRedirect,
  resolveResetPasswordRedirect,
  resolveWildcardRedirect,
} from '../src/lib/routing.ts';

describe('RF21 routing guards (pure logic)', () => {
  it('maps each role to its canonical home path', () => {
    assert.equal(homePathForRole('ADMIN'), '/admin');
    assert.equal(homePathForRole('RECEPTION'), '/reception');
    assert.equal(homePathForRole('CUSTOMER'), '/app');
  });

  it('redirects authenticated users away from guest routes', () => {
    assert.equal(resolveGuestRedirect('ADMIN'), '/admin');
    assert.equal(resolveGuestRedirect('RECEPTION'), '/reception');
    assert.equal(resolveGuestRedirect('CUSTOMER'), '/app');
    assert.equal(resolveGuestRedirect(null), null);
  });

  it('allows /reset-password when an initial non-empty token was latched, even with active session', () => {
    assert.equal(resolveResetPasswordRedirect('ADMIN', true), null);
    assert.equal(resolveResetPasswordRedirect('RECEPTION', true), null);
    assert.equal(resolveResetPasswordRedirect('CUSTOMER', true), null);
    assert.equal(resolveResetPasswordRedirect(null, true), null);
  });

  it('redirects /reset-password without token when session is active', () => {
    assert.equal(resolveResetPasswordRedirect('ADMIN', false), '/admin');
    assert.equal(resolveResetPasswordRedirect('RECEPTION', false), '/reception');
    assert.equal(resolveResetPasswordRedirect('CUSTOMER', false), '/app');
    assert.equal(resolveResetPasswordRedirect(null, false), null);
  });

  it('redirects wildcard unknown paths to role home when authenticated or landing when guest', () => {
    assert.equal(resolveWildcardRedirect('ADMIN'), '/admin');
    assert.equal(resolveWildcardRedirect('RECEPTION'), '/reception');
    assert.equal(resolveWildcardRedirect('CUSTOMER'), '/app');
    assert.equal(resolveWildcardRedirect(null), '/');
  });

  it('detects non-empty reset tokens safely', () => {
    assert.equal(hasNonEmptyResetToken('?token=abc123'), true);
    assert.equal(hasNonEmptyResetToken('?foo=1&token=xyz'), true);
    assert.equal(hasNonEmptyResetToken('?token=   '), false);
    assert.equal(hasNonEmptyResetToken('?token='), false);
    assert.equal(hasNonEmptyResetToken(''), false);
  });
});
