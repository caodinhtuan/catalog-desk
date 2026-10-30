import {numbers} from "../shared/number-format.ts";

export function initializeNumbers(signal: AbortSignal): void {
    for (const input of document.querySelectorAll<HTMLInputElement>('input[type="number"], input[data-number-field]')) {
        // HTML number controls cannot display group separators. Keep the same
        // field/name and bounds; forms.ts validates the integer before submission.
        input.dataset.numberField = '';
        input.type = 'text';
        input.inputMode = input.min.startsWith('-') ? 'text' : 'numeric';
        input.value = numbers.format(input.value);
        input.addEventListener('input', () => {
            if (input.composing) return;
            const offset = numbers.raw(input.value.slice(0, input.selectionStart ?? input.value.length)).length;
            input.value = numbers.format(input.value);
            let caret = 0, rawLength = 0;
            while (caret < input.value.length && rawLength < offset) {
                if (input.value[caret] !== ',') rawLength++;
                caret++;
            }
            input.setSelectionRange(caret, caret);
        }, {signal});
        input.addEventListener('compositionstart', () => {
            input.composing = true;
        }, {signal});
        input.addEventListener('compositionend', () => {
            input.composing = false;
            input.dispatchEvent(new Event('input', {bubbles: true}));
        }, {signal});
    }
    // Fires for native submission and new FormData() used by SPA navigation.
    for (const form of document.forms) {
        form.addEventListener('formdata', event => {
            for (const input of form.querySelectorAll<HTMLInputElement>('input[data-number-field]')) {
                if (input.name && !input.disabled) event.formData.set(input.name, numbers.raw(input.value));
            }
        }, {signal});
        form.addEventListener('reset', () => queueMicrotask(() => {
            for (const input of form.querySelectorAll<HTMLInputElement>('input[data-number-field]')) input.value = numbers.format(input.value);
        }), {signal});
    }
}
