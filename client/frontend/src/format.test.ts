import { expect, test } from 'vitest';
import { backupName, daysSince, formatDay, formatMonth, formatSize, pickParts, priceToText, textToPrice, textToQuantity } from './format';

test.each([
  ['349', 34900],
  ['349,5', 34950],
  ['349.05', 34905],
  ['1 249,50 kr', 124950],
  ['1\u00a0249', 124900],
  ['0', 0],
  ['', null],
  ['  ', null],
  ['1,249,50', undefined],
  ['1.249', undefined],
  ['-5', undefined],
  ['gratis', undefined],
])('reads the price %j', (text, ore) => expect(textToPrice(text)).toBe(ore));

test('a price survives being edited', () => {
  for (const ore of [0, 5, 34900, 124950, 1999]) expect(textToPrice(priceToText(ore))).toBe(ore);
});

test.each([['3', 3], [' 12 ', 12], ['0', 0], ['', undefined], ['1,5', undefined], ['-1', undefined]])(
  'reads the quantity %j',
  (text, quantity) => expect(textToQuantity(text)).toBe(quantity),
);

test.each([[512_000, '0,5 MB'], [15_640_000_000, '15,6 GB']])('shows %d bytes', (bytes, text) => expect(formatSize(bytes)).toBe(text));

test('writes a day so that files sort by it', () => expect(formatDay(new Date(2026, 0, 5, 23, 59))).toBe('2026-01-05'));

test('names a month', () => expect(formatMonth('2026-12')).toBe('december 2026'));

test('counts whole days', () => {
  const now = Date.parse('2026-12-26T12:00:00Z');
  expect(daysSince('2026-12-19T12:00:00Z', now)).toBe(7);
  expect(daysSince('2026-12-19T12:00:01Z', now)).toBe(6);
});

test('names a backup so that the Windows client recognises it', () => {
  expect(backupName(new Date(2026, 0, 2, 3, 4, 5))).toBe('Batdelsbasen 2026-01-02 03.04.05.zip');
});

test('picks parts from as few places as possible', () => {
  const stock = [{ quantity: 9 }, { quantity: 3 }, { quantity: 4 }];
  expect(pickParts(stock, 3)).toEqual([0, 3, 0]);
  expect(pickParts(stock, 4)).toEqual([0, 0, 4]);
  expect(pickParts(stock, 14)).toEqual([9, 1, 4]);
});
