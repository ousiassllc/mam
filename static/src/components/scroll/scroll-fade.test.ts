import { describe, expect, it } from 'vitest';
import { hasMoreBelow } from './scroll-fade';

describe('hasMoreBelow', () => {
  it('is false for a box that fits whole', () => {
    expect(hasMoreBelow({ scrollTop: 0, clientHeight: 622, scrollHeight: 622 })).toBe(false);
  });

  it('is true for a box that is cut at the bottom (302 shown of 424)', () => {
    expect(hasMoreBelow({ scrollTop: 0, clientHeight: 302, scrollHeight: 424 })).toBe(true);
    expect(hasMoreBelow({ scrollTop: 100, clientHeight: 302, scrollHeight: 424 })).toBe(true);
  });

  it('is false once scrolled to the end, also at a fractional position', () => {
    expect(hasMoreBelow({ scrollTop: 122, clientHeight: 302, scrollHeight: 424 })).toBe(false);
    expect(hasMoreBelow({ scrollTop: 121.4, clientHeight: 302, scrollHeight: 424 })).toBe(false);
  });
});
