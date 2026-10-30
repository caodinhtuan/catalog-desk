import test from 'node:test';
import assert from 'node:assert/strict';
import {numbers} from "../../frontend/src/shared/number-format.ts";

test('groups integers without losing int64 precision or signs', () => {
    for (const [raw, formatted] of [
        ['0', '0'], ['999', '999'], ['1000', '1,000'], ['1200000', '1,200,000'],
        ['-1000000', '-1,000,000'], ['9223372036854775807', '9,223,372,036,854,775,807'],
        ['', ''], ['-', '-'], ['12x', '12x'], ['1.5', '1.5'],
    ]) {
        assert.equal(numbers.format(raw), formatted);
        assert.equal(numbers.raw(formatted), raw);
    }
});

test('formatted and pasted values remain stable on SPA initialization', () => {
    assert.equal(numbers.format('1,234,567'), '1,234,567');
    assert.equal(numbers.raw('-1,234'), '-1234');
});
