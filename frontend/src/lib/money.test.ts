import { describe, expect, it } from 'vitest';
import { formatMoneyMinor, parseMajorToMinor } from './money';

describe('money helpers', () => {
  it('formats integer minor units accurately', () => {
    expect(formatMoneyMinor(18000, 'INR')).toBe('₹180.00');
    expect(formatMoneyMinor(5050, 'INR')).toBe('₹50.50');
    expect(formatMoneyMinor(5, 'INR')).toBe('₹0.05');
    expect(formatMoneyMinor(0, 'INR')).toBe('₹0.00');
  });

  it('parses decimal strings to integer minor units without floats', () => {
    expect(parseMajorToMinor('180')).toBe(18000);
    expect(parseMajorToMinor('180.5')).toBe(18050);
    expect(parseMajorToMinor('19.99')).toBe(1999);
    expect(parseMajorToMinor('0.05')).toBe(5);
    expect(parseMajorToMinor('-10')).toBeNull();
    expect(parseMajorToMinor('12.345')).toBeNull();
    expect(parseMajorToMinor('abc')).toBeNull();
  });
});
