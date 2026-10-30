import {numbers} from "../shared/number-format.ts";
import {quantityError} from "../shared/order-quantity.ts";

export function initializeOrderItems(signal: AbortSignal): void {
    const messages: Record<string, string> = JSON.parse(document.body.dataset.validationMessages || "{}");
    let cancelActive: (() => void) | undefined;

    for (const cell of document.querySelectorAll<HTMLElement>("[data-order-quantity]")) {
        const display = cell.querySelector<HTMLButtonElement>("[data-quantity-display]");
        const form = cell.querySelector<HTMLFormElement>("[data-quantity-form]");
        const input = cell.querySelector<HTMLInputElement>("[data-quantity-input]");
        const feedback = cell.querySelector<HTMLElement>("[data-quantity-error]");
        const cancelButton = cell.querySelector<HTMLButtonElement>("[data-quantity-cancel]");
        if (!display || !form || !input || !feedback || !cancelButton) continue;
        const original = cell.dataset.quantity ?? input.value;

        const showError = (message: string): void => {
            feedback.textContent = messages[message] || message;
            feedback.hidden = !message;
            if (message) {
                input.setAttribute("aria-invalid", "true");
                input.setAttribute("aria-describedby", feedback.id);
            } else {
                input.removeAttribute("aria-invalid");
                input.removeAttribute("aria-describedby");
            }
        };
        const cancel = (): void => {
            input.value = numbers.format(original);
            input.dispatchEvent(new Event("input", {bubbles: true}));
            showError("");
            form.hidden = true;
            display.hidden = false;
            if (cancelActive === cancel) cancelActive = undefined;
            display.focus();
        };
        const edit = (): void => {
            if (cancelActive && cancelActive !== cancel) cancelActive();
            cancelActive = cancel;
            if (form.hidden) {
                input.value = numbers.format(original);
                showError("");
            }
            form.hidden = false;
            display.hidden = true;
            input.focus();
            input.select();
        };

        display.addEventListener("dblclick", edit, {signal});
        display.addEventListener("keydown", event => {
            if (event.key === "Enter" || event.key === "F2") {
                event.preventDefault();
                edit();
            }
        }, {signal});
        input.addEventListener("input", () => showError(quantityError(input.value)), {signal});
        form.addEventListener("keydown", event => {
            if (event.key === "Escape") {
                event.preventDefault();
                event.stopPropagation();
                cancel();
            }
        }, {signal});
        form.addEventListener("submit", event => {
            const message = quantityError(input.value);
            showError(message);
            if (message) {
                event.preventDefault();
                event.stopImmediatePropagation();
                input.focus();
            }
        }, {capture: true, signal});
        cancelButton.addEventListener("click", cancel, {signal});
        // A failed server response keeps the submitted value and inline message.
        if (!form.hidden) cancelActive = cancel;
    }
}
