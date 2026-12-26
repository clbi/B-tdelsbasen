import { expect, test } from 'vitest';
import { formatSize, priceToText, textToPrice, textToQuantity } from './format';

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
