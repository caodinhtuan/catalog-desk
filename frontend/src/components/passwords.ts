// Enhance every password control, including ones without a .field wrapper.
export function initializePasswords(signal: AbortSignal): void {
    const messages: Record<string, string> = JSON.parse(document.body.dataset.validationMessages || '{}');
    for (const input of document.querySelectorAll<HTMLInputElement>('input[type="password"], input[data-password-field]')) {
        input.dataset.passwordField = '';
        let wrapper = input.parentElement;
        if (!wrapper?.classList.contains('control-wrap')) {
            wrapper = document.createElement('div');
            wrapper.className = 'control-wrap';
            input.before(wrapper);
            wrapper.append(input);
        }
        wrapper.classList.add('password-control');
        let button = wrapper.querySelector<HTMLButtonElement>('[data-password-toggle]');
        if (!button) {
            button = document.createElement('button');
            button.type = 'button';
            button.className = 'password-toggle';
            button.dataset.passwordToggle = '';
            wrapper.append(button);
        }
        const toggle = button;
        if (input.id) toggle.setAttribute('aria-controls', input.id);
        const update = (visible: boolean): void => {
            input.type = visible ? 'text' : 'password';
            const label = visible ? 'Hide password' : 'Show password';
            toggle.setAttribute('aria-label', messages[label] || label);
            toggle.title = messages[label] || label;
            toggle.setAttribute('aria-pressed', String(visible));
            toggle.disabled = input.disabled;
            toggle.innerHTML = `<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">${visible
                ? '<path d="m3 3 18 18M10.6 10.6a2 2 0 0 0 2.8 2.8M9.9 5.2A10.8 10.8 0 0 1 12 5c6 0 10 7 10 7a19 19 0 0 1-3.1 3.8M6.3 6.3A22 22 0 0 0 2 12s4 7 10 7a12 12 0 0 0 5.7-1.7"/>'
                : '<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>'}</svg>`;
        };
        update(false);
        toggle.addEventListener('click', () => update(input.type === 'password'), {signal});
        input.form?.addEventListener('reset', () => update(false), {signal});
    }
}
