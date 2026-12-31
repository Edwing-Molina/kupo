import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildLoginShortcutURL,
  detectInstallPlatform,
  isStandaloneDisplayMode,
  shouldAutoRefreshPath,
} from '../src/lib/pwa.ts';

describe('RF21 auto-refresh fail-closed allowlist', () => {
  it('allows auto-refresh for /api/v1/auth/me and non-auth API routes', () => {
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/me'), true);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/me?check=1'), true);
    assert.equal(shouldAutoRefreshPath('/api/v1/customer/portal'), true);
    assert.equal(shouldAutoRefreshPath('/api/v1/admin/business/profile'), true);
    assert.equal(shouldAutoRefreshPath('/api/v1/reception/stamps'), true);
  });

  it('blocks auto-refresh for all other /api/v1/auth/* endpoints, unknown paths and traversal attempts', () => {
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/refresh'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/logout'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/login/staff'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/login/customer'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/register/business'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/register/customer'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/forgot-password'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/reset-password'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/auth/future-endpoint'), false);
    assert.equal(shouldAutoRefreshPath('/api/v1/admin/../auth/login/staff'), false);
    assert.equal(shouldAutoRefreshPath('//evil.example/api/v1/customer/portal'), false);
    assert.equal(shouldAutoRefreshPath('https://evil.example/api/v1/auth/me'), false);
    assert.equal(shouldAutoRefreshPath('/api/v2/auth/login'), false);
  });
});

describe('RF22 PWA platform detection and shortcut helpers', () => {
  it('detects iPhone Safari', () => {
    const platform = detectInstallPlatform({
      userAgent:
        'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1',
      platform: 'iPhone',
      maxTouchPoints: 5,
    });
    assert.equal(platform, 'ios-safari');
  });

  it('detects iPadOS 13+ reporting Macintosh with touch points', () => {
    const platform = detectInstallPlatform({
      userAgent:
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15',
      platform: 'MacIntel',
      maxTouchPoints: 5,
    });
    assert.equal(platform, 'ios-safari');
  });

  it('detects iOS Chrome as ios-other', () => {
    const platform = detectInstallPlatform({
      userAgent:
        'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/130.0.0.0 Mobile/15E148 Safari/604.1',
      platform: 'iPhone',
      maxTouchPoints: 5,
    });
    assert.equal(platform, 'ios-other');
  });

  it('detects embedded in-app webviews (WhatsApp, Instagram, Facebook)', () => {
    assert.equal(
      detectInstallPlatform({
        userAgent:
          'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Instagram 350.0',
        platform: 'iPhone',
        maxTouchPoints: 5,
      }),
      'in-app-webview',
    );
    assert.equal(
      detectInstallPlatform({
        userAgent:
          'Mozilla/5.0 (Linux; Android 14; Pixel 8 Build/AP1A; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/128.0.0.0 Mobile Safari/537.36',
        platform: 'Linux armv8l',
        maxTouchPoints: 5,
      }),
      'in-app-webview',
    );
  });

  it('detects Android browser and Desktop browser', () => {
    assert.equal(
      detectInstallPlatform({
        userAgent:
          'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Mobile Safari/537.36',
        platform: 'Linux armv8l',
        maxTouchPoints: 5,
      }),
      'android-other',
    );
    assert.equal(
      detectInstallPlatform({
        userAgent:
          'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Safari/537.36',
        platform: 'Win32',
        maxTouchPoints: 0,
      }),
      'desktop-other',
    );
  });

  it('detects standalone display mode across Chromium and iOS Safari', () => {
    assert.equal(isStandaloneDisplayMode({ matchMediaStandalone: true, navigatorStandalone: false }), true);
    assert.equal(isStandaloneDisplayMode({ matchMediaStandalone: false, navigatorStandalone: true }), true);
    assert.equal(isStandaloneDisplayMode({ matchMediaStandalone: false, navigatorStandalone: false }), false);
    assert.equal(isStandaloneDisplayMode({ matchMediaStandalone: false }), false);
  });

  it('builds canonical /login shortcut URL and rejects non-http(s) origins', () => {
    assert.equal(buildLoginShortcutURL('https://kupo.pages.dev'), 'https://kupo.pages.dev/login');
    assert.equal(buildLoginShortcutURL('https://kupo.pages.dev/'), 'https://kupo.pages.dev/login');
    assert.equal(buildLoginShortcutURL('http://localhost:5173///'), 'http://localhost:5173/login');
    assert.equal(buildLoginShortcutURL('null'), '/login');
    assert.equal(buildLoginShortcutURL('javascript:alert(1)'), '/login');
  });
});
