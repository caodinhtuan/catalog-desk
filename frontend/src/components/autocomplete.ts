import {setActionButton} from '../shared/button.ts';

export function initializeAutocomplete(_signal: AbortSignal): void {
    const messages: Record<string, string> = JSON.parse(document.body.dataset.validationMessages || "{}");
    const t = (key: string) => messages[key] || key;
    for (const select of document.querySelectorAll<HTMLSelectElement>('select:not([data-lookup-url]):not([multiple])')) {
        if (select._autocompleteInput) continue;
        const wrapper = select.closest('.control-wrap');
        if (!wrapper) continue;
        const input = document.createElement('input');
        input.type = 'search';
        input.id = `${select.id}-search`;
        input.dataset.autocompleteInput = '';
        if (select.classList.contains('pagination-select')) input.classList.add('pagination-select');
        input.autocomplete = 'off';
        input.placeholder = select.options[0]?.textContent?.trim() || '';
        input.disabled = select.disabled;
        input.setAttribute('role', 'combobox');
        input.setAttribute('aria-autocomplete', 'list');
        input.setAttribute('aria-expanded', 'false');
        const list = document.createElement('div');
        list.id = `${select.id}-options`;
        list.className = 'autocomplete-options';
        list.setAttribute('role', 'listbox');
        list.hidden = true;
        input.setAttribute('aria-controls', list.id);
        for (const attr of ['aria-invalid', 'aria-describedby']) {
            if (select.hasAttribute(attr)) input.setAttribute(attr, select.getAttribute(attr) ?? '');
        }
        const label = document.querySelector<HTMLLabelElement>(`label[for="${CSS.escape(select.id)}"]`);
        if (label) label.htmlFor = input.id;
        list.setAttribute('aria-label', label?.textContent?.trim() || select.name);
        select._autocompleteInput = input;
        select.hidden = true;
        wrapper.append(input, list);
        const options = () => [...select.options].filter(option => !option.disabled && !option.hidden).map(option => ({
            value: option.value,
            label: option.textContent?.trim() || ''
        }));
        let visible: Array<{ value: string; label: string }> = [], active = -1;
        const selectedLabel = () => options().find(option => option.value === select.value && option.value)?.label || '';
        input.value = selectedLabel();

        function close() {
            list.hidden = true;
            input.setAttribute('aria-expanded', 'false');
            input.removeAttribute('aria-activedescendant');
            active = -1;
        }

        function choose(option: { value: string; label: string }) {
            select.value = option.value;
            input.value = selectedLabel();
            select.dispatchEvent(new Event('input', {bubbles: true}));
            select.dispatchEvent(new Event('change', {bubbles: true}));
            close();
        }

        function highlight(index: number) {
            active = index;
            [...list.querySelectorAll<HTMLButtonElement>('[role="option"]')].forEach((button, i) => {
                button.dataset.active = String(i === active);
                if (i === active) {
                    input.setAttribute('aria-activedescendant', button.id);
                    button.scrollIntoView({block: 'nearest'});
                }
            });
        }

        function open(filter = '') {
            const query = filter.trim().toLocaleLowerCase();
            visible = options().filter(option => (!select.required || option.value) && option.label.toLocaleLowerCase().includes(query)).slice(0, 50);
            list.replaceChildren();
            visible.forEach((option, index) => {
                const button = document.createElement('button');
                button.type = 'button';
                button.tabIndex = -1;
                button.id = `${list.id}-${index}`;
                button.className = 'autocomplete-option';
                button.setAttribute('role', 'option');
                button.setAttribute('aria-selected', String(option.value === select.value));
                setActionButton(button, option.label, 'chevron-right');
                button.addEventListener('pointerdown', event => event.preventDefault());
                button.addEventListener('click', () => choose(option));
                list.append(button);
            });
            if (!visible.length) {
                const empty = document.createElement('p');
                empty.className = 'm-0 px-3 py-2 text-xs text-slate-500';
                empty.setAttribute('role', 'status');
                empty.textContent = t('No results found.');
                list.append(empty);
            }
            list.hidden = false;
            const bounds = input.getBoundingClientRect();
            const below = window.innerHeight - bounds.bottom;
            list.dataset.placement = below < Math.min(list.scrollHeight, 240) + 8 && bounds.top > below ? 'top' : 'bottom';
            input.setAttribute('aria-expanded', 'true');
            input.removeAttribute('aria-activedescendant');
            active = -1;
        }

        input.addEventListener('focus', () => open());
        input.addEventListener('click', () => {
            if (list.hidden) open();
        });
        input.addEventListener('input', () => {
            if (input.value !== selectedLabel()) {
                select.value = '';
                select.dispatchEvent(new Event('input', {bubbles: true}));
            }
            open(input.value);
        });
        input.addEventListener('blur', () => {
            close();
            select.dispatchEvent(new Event('blur'));
        });
        input.addEventListener('keydown', event => {
            if (['ArrowDown', 'ArrowUp'].includes(event.key)) {
                event.preventDefault();
                if (list.hidden) open(input.value === selectedLabel() ? '' : input.value);
                if (visible.length) highlight(active < 0 ? (event.key === 'ArrowDown' ? 0 : visible.length - 1) : (active + (event.key === 'ArrowDown' ? 1 : -1) + visible.length) % visible.length);
            } else if (event.key === 'Enter' && !list.hidden) {
                event.preventDefault();
                if (active >= 0) choose(visible[active]);
                else if (visible.length === 1) choose(visible[0]);
            } else if (event.key === 'Escape') {
                event.preventDefault();
                input.value = selectedLabel();
                close();
            } else if (event.key === 'Tab') close();
        });
        select.addEventListener('change', () => {
            input.value = selectedLabel();
        });
        select.form?.addEventListener('reset', () => requestAnimationFrame(() => {
            input.value = selectedLabel();
            close();
        }));
    }
}
