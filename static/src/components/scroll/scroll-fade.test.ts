import { describe, expect, it } from 'vitest';
import { hasMoreAbove, hasMoreBelow, snappedHeight } from './scroll-fade';

describe('hasMoreAbove', () => {
  it('is false at the top, also within the slack of a fractional position', () => {
    expect(hasMoreAbove({ scrollTop: 0 })).toBe(false);
    expect(hasMoreAbove({ scrollTop: 0.6 })).toBe(false);
  });

  it('is true once scrolled away from the top', () => {
    expect(hasMoreAbove({ scrollTop: 2 })).toBe(true);
    expect(hasMoreAbove({ scrollTop: 122 })).toBe(true);
  });
});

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

describe('snappedHeight', () => {
  // The entries of the side menu: 40px high, 8px apart (a pitch of 48); the peek is 28px.
  it('shows whole entries and the top of the next one, the most that fits', () => {
    expect(snappedHeight(92, 424, 48, 28)).toBe(76); // 1 whole entry + 28 (the box of 92 would have cut the second one across its text)
    expect(snappedHeight(124, 424, 48, 28)).toBe(124); // 2 whole + 28: exact
    expect(snappedHeight(150, 424, 48, 28)).toBe(124);
    expect(snappedHeight(171, 424, 48, 28)).toBe(124);
    expect(snappedHeight(172, 424, 48, 28)).toBe(172);
  });

  it('leaves the box whole when the content fits or there is no room for an entry and the peek', () => {
    expect(snappedHeight(430, 424, 48, 28)).toBeNull();
    expect(snappedHeight(70, 424, 48, 28)).toBeNull();
    expect(snappedHeight(300, 424, 0, 28)).toBeNull(); // fewer than two entries: no pitch
  });
});
