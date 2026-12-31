import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildGoogleMapsCoordsURL,
  effectiveGoogleMapsURL,
  isSafeGoogleMapsURL,
  parseGoogleMapsCoordinates,
} from '../src/lib/location/mapsUrl.ts';

describe('RF23 / RNF15 frontend Google Maps URL safety and parsing', () => {
  it('accepts official HTTPS Google Maps URLs and rejects unsafe or lookalike URLs', () => {
    assert.equal(isSafeGoogleMapsURL('https://maps.app.goo.gl/CafeKupo123'), true);
    assert.equal(isSafeGoogleMapsURL('https://goo.gl/maps/abc123'), true);
    assert.equal(isSafeGoogleMapsURL('https://www.google.com/maps/place/Cafe/@20.96,-89.59,17z'), true);
    assert.equal(
      isSafeGoogleMapsURL(
        'https://www.google.com/maps/place/Pavia+barber/@20.967306,-89.591957,20z/data=!4m6!3m5!1s0x8f56711c059eadb1:0x3d488b892aa64493!8m2!3d20.96741!4d-89.5917982!16s%2Fg%2F1ptxstln5!18m1!1e1',
      ),
      true,
    );
    assert.equal(isSafeGoogleMapsURL('https://www.google.com.mx/maps/search/?api=1&query=20.96,-89.59'), true);
    assert.equal(isSafeGoogleMapsURL('https://maps.google.com/?q=20.96,-89.59'), true);

    assert.equal(isSafeGoogleMapsURL('http://www.google.com/maps'), false);
    assert.equal(isSafeGoogleMapsURL('javascript:alert(1)'), false);
    assert.equal(isSafeGoogleMapsURL('https://evil.example/maps'), false);
    assert.equal(isSafeGoogleMapsURL('https://www.google.com/maps-phishing'), false);
    assert.equal(isSafeGoogleMapsURL('https://goo.gl/other'), false);
    assert.equal(isSafeGoogleMapsURL('https://maps.app.goo.gl/'), false);
    assert.equal(isSafeGoogleMapsURL('https://user:pass@www.google.com/maps'), false);
    assert.equal(isSafeGoogleMapsURL('https://www.google.com:8443/maps'), false);
    assert.equal(isSafeGoogleMapsURL('https://www.google.com./maps'), false);
    assert.equal(isSafeGoogleMapsURL('https://www.google.com/maps\\@evil.com'), false);
    assert.equal(isSafeGoogleMapsURL('https://google.atk.xyz/maps/place/Cafe'), false);
    assert.equal(isSafeGoogleMapsURL('https://www.google.pwn.io/maps/place/Cafe'), false);
    assert.equal(isSafeGoogleMapsURL('https://maps.google.abc.org/'), false);
    assert.equal(isSafeGoogleMapsURL('https://google.icu/maps'), false);
    assert.equal(isSafeGoogleMapsURL('https://www.google.com/maps/../url?q=https://evil.example'), false);
    assert.equal(isSafeGoogleMapsURL('https://www.google.com/maps/%2e%2e/url'), false);
    assert.equal(isSafeGoogleMapsURL('https://maps.app.goo.gl/abc\n123'), false);
    assert.equal(isSafeGoogleMapsURL('https://maps.app.goo.gl/abc\u202E123'), false);
    assert.equal(isSafeGoogleMapsURL(''), false);
    assert.equal(isSafeGoogleMapsURL(null), false);
  });

  it('extracts coordinates prioritizing !3d!4d over @lat,lng and supports query params', () => {
    assert.deepEqual(
      parseGoogleMapsCoordinates(
        'https://www.google.com/maps/place/Cafe/@20.970000,-89.600000,17z/data=!8m2!3d20.967370!4d-89.592586',
      ),
      { lat: 20.96737, lng: -89.592586 },
    );
    assert.deepEqual(
      parseGoogleMapsCoordinates('https://www.google.com/maps/place/Calle+60/@20.967370,-89.592586,17z'),
      { lat: 20.96737, lng: -89.592586 },
    );
    assert.deepEqual(parseGoogleMapsCoordinates('https://maps.google.com/?q=20.967370,-89.592586'), {
      lat: 20.96737,
      lng: -89.592586,
    });
    assert.equal(parseGoogleMapsCoordinates('https://maps.app.goo.gl/CafeKupo123'), null);
  });

  it('builds effective Google Maps URL preferring explicit maps_url over coordinate fallback', () => {
    assert.equal(
      effectiveGoogleMapsURL('https://maps.app.goo.gl/CafeKupo', { lat: 20.96737, lng: -89.592586 }),
      'https://maps.app.goo.gl/CafeKupo',
    );
    assert.equal(
      effectiveGoogleMapsURL('', { lat: 20.96737, lng: -89.592586 }),
      buildGoogleMapsCoordsURL({ lat: 20.96737, lng: -89.592586 }),
    );
    assert.equal(
      effectiveGoogleMapsURL('https://evil.example/phish', { lat: 20.96737, lng: -89.592586 }),
      'https://www.google.com/maps/search/?api=1&query=20.967370,-89.592586',
    );
    assert.equal(effectiveGoogleMapsURL(null, null), null);
  });
});
