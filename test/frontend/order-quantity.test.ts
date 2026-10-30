import test from "node:test";
import assert from "node:assert/strict";
import {quantityError} from "../../frontend/src/shared/order-quantity.ts";

test("inline quantity only accepts positive whole numbers up to 10000", () => {
    for (const value of ["1", "2", "10,000", "10000"]) assert.equal(quantityError(value), "");
    for (const value of ["0", "000"]) assert.equal(quantityError(value), "Quantity must be greater than zero.");
    for (const value of ["", "-1", "1.5", "abc", "1e3"]) assert.equal(quantityError(value), "Enter a positive whole number.");
    for (const value of ["10001", "9223372036854775807"]) assert.equal(quantityError(value), "Quantity cannot exceed 10,000.");
});
