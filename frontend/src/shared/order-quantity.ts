import {numbers} from "./number-format.ts";

// Inline editing never treats zero as removal; that is a separate order action.
export function quantityError(value: string): string {
    const raw = numbers.raw(value).trim();
    if (!/^\d+$/.test(raw)) return "Enter a positive whole number.";
    const quantity = BigInt(raw);
    if (quantity === 0n) return "Quantity must be greater than zero.";
    if (quantity > 10000n) return "Quantity cannot exceed 10,000.";
    return "";
}
