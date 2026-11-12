import {type LookupItem, LookupSearch} from './remote-lookup.ts';
import {setActionButton} from '../shared/button.ts';

export function initializeRemoteAutocomplete(signal: AbortSignal): void {
    const messages: Record<string, string> = JSON.parse(document.body.dataset.validationMessages || '{}');
    const t = (key: string) => messages[key] || key;
    for (const select of document.querySelectorAll<HTMLSelectElement>('select[data-lookup-url]')) {
        if (select._autocompleteInput) continue;
        const wrapper = select.closest('.control-wrap');
        if (!wrapper) continue;
        const search = new LookupSearch(signal);
        let timer: ReturnType<typeof setTimeout> | undefined;
        let items: LookupItem[] = [], active = -1, cursor = '', query = '';
        const input = document.createElement('input');
        input.type = 'search';
        input.id = `${select.id}-search`;
        input.autocomplete = 'off';
        input.maxLength = 200;
        input.placeholder = select.options[0]?.textContent?.trim() || '';
        input.dataset.autocompleteInput = '';
        input.disabled = select.disabled;
        input.setAttribute('role', 'combobox');
        input.setAttribute('aria-autocomplete', 'list');
        input.setAttribute('aria-description', t('Page Down loads more choices. Enter retries after an error.'));
        input.setAttribute('aria-expanded', 'false');
        for (const attr of ['aria-invalid', 'aria-describedby']) if (select.hasAttribute(attr)) input.setAttribute(attr, select.getAttribute(attr)!);
        const label = document.querySelector<HTMLLabelElement>(`label[for="${CSS.escape(select.id)}"]`);
        if (label) label.htmlFor = input.id;
        const list = document.createElement('div');
        list.id = `${select.id}-options`;
        list.className = 'autocomplete-options';
        list.hidden = true;
        list.setAttribute('role', 'listbox');
        list.setAttribute('aria-label', label?.textContent?.trim() || select.name);
        input.setAttribute('aria-controls', list.id);
        const labelSelected = () => select.value ? select.selectedOptions[0]?.textContent?.trim() || '' : '';
        input.value = labelSelected();
        select._autocompleteInput = input;
        select.hidden = true;
        wrapper.append(input, list);
        const fixed = () => [...select.options].filter(o => !o.value || o.value === 'new');
        const status = (text: string) => {
            const p = document.createElement('p');
            p.className = 'm-0 px-3 py-2 text-xs text-slate-500';
            p.setAttribute('role', 'status');
            p.textContent = t(text);
            list.append(p);
        };
        const close = () => {
            clearTimeout(timer);
            search.cancel();
            list.hidden = true;
            input.setAttribute('aria-expanded', 'false');
            input.removeAttribute('aria-activedescendant');
            active = -1;
        };
        const choose = (item: LookupItem) => {
            let option = [...select.options].find(o => o.value === item.id);
            if (!option) {
                option = new Option(item.label, item.id);
                option.dataset.status = item.status || '';
                option.dataset.parentValue = item.parent_id || '';
                select.add(option);
            }
            select.value = item.id;
            input.value = labelSelected();
            select.dispatchEvent(new Event('input', {bubbles: true}));
            select.dispatchEvent(new Event('change', {bubbles: true}));
            close();
        };

        function render(page: LookupItem[], next = '') {
            items = [...fixed().filter(o => o.value || !select.required).map(o => ({
                id: o.value,
                label: o.textContent?.trim() || ''
            })), ...page];
            cursor = next;
            active = -1;
            list.replaceChildren();
            items.forEach((item, index) => {
                const button = document.createElement('button');
                button.type = 'button';
                button.tabIndex = -1;
                button.id = `${list.id}-${index}`;
                button.className = 'autocomplete-option';
                button.setAttribute('role', 'option');
                button.setAttribute('aria-selected', String(item.id === select.value));
                setActionButton(button, item.label, 'chevron-right');
                button.addEventListener('pointerdown', e => e.preventDefault(), {signal});
                button.addEventListener('click', () => choose(item), {signal});
                list.append(button);
            });
            if (!page.length) status('No results found.');
            if (cursor) {
                const more = document.createElement('button');
                more.type = 'button';
                more.className = 'autocomplete-option';
                setActionButton(more, t('Load more'), 'chevron-down');
                more.addEventListener('pointerdown', e => e.preventDefault(), {signal});
                more.addEventListener('click', () => void load(cursor), {signal});
                list.append(more);
            }
            list.removeAttribute('aria-busy');
        }

        async function load(next = '') {
            items = [];
            active = -1;
            input.removeAttribute('aria-activedescendant');
            const url = new URL(select.dataset.lookupUrl!, location.href);
            url.searchParams.set('q', query);
            if (next) url.searchParams.set('cursor', next);
            if (select.name === 'address_id') {
                const customer = select.form?.querySelector<HTMLSelectElement>('[name="customer_id"]')?.value;
                if (!customer) {
                    render([]);
                    return;
                }
                url.searchParams.set('customer_id', customer);
            }
            list.replaceChildren();
            status('Loading…');
            list.setAttribute('aria-busy', 'true');
            try {
                const page = await search.load(url);
                if (!page) return;
                // Native select retains only placeholders/current selection. Search
                // pages live in the listbox, so repeated paging cannot grow DOM.
                const keep = new Set([...fixed(), ...select.selectedOptions]);
                for (const o of [...select.options]) if (!keep.has(o)) o.remove();
                render(page.items, page.next_cursor);
            } catch {
                list.replaceChildren();
                status('Could not load choices.');
                list.removeAttribute('aria-busy');
                const retry = document.createElement('button');
                retry.type = 'button';
                retry.className = 'autocomplete-option';
                setActionButton(retry, t('Retry'), 'refresh');
                retry.addEventListener('pointerdown', e => e.preventDefault(), {signal});
                retry.addEventListener('click', () => void load(next), {signal});
                list.append(retry);
            }
        }

        function open(debounce = false) {
            items = [];
            active = -1;
            search.cancel();
            clearTimeout(timer);
            list.hidden = false;
            input.setAttribute('aria-expanded', 'true');
            const bounds = input.getBoundingClientRect();
            list.dataset.placement = window.innerHeight - bounds.bottom < 250 && bounds.top > 250 ? 'top' : 'bottom';
            query = input.value === labelSelected() ? '' : input.value;
            if (debounce) {
                list.replaceChildren();
                status('Loading…');
                timer = setTimeout(() => void load(), 250);
            } else void load();
        }

        const highlight = (index: number) => {
            active = index;
            [...list.querySelectorAll<HTMLButtonElement>('[role="option"]')].forEach((b, i) => {
                b.dataset.active = String(i === index);
                if (i === index) {
                    input.setAttribute('aria-activedescendant', b.id);
                    b.scrollIntoView({block: 'nearest'});
                }
            });
        };
        input.addEventListener('focus', () => open(), {signal});
        input.addEventListener('click', () => {
            if (list.hidden) open();
        }, {signal});
        input.addEventListener('input', () => {
            if (input.value !== labelSelected()) {
                select.value = '';
                select.dispatchEvent(new Event('input', {bubbles: true}));
            }
            open(true);
        }, {signal});
        input.addEventListener('blur', () => {
            close();
            input.value = labelSelected();
            select.dispatchEvent(new Event('blur'));
        }, {signal});
        input.addEventListener('keydown', e => {
            if (['ArrowDown', 'ArrowUp'].includes(e.key)) {
                e.preventDefault();
                if (list.hidden) {
                    open();
                    return;
                }
                if (items.length) highlight(active < 0 ? (e.key === 'ArrowDown' ? 0 : items.length - 1) :
                    (active + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length);
            } else if (e.key === 'PageDown' && !list.hidden && cursor) {
                e.preventDefault();
                void load(cursor);
            } else if (e.key === 'Enter' && !list.hidden) {
                e.preventDefault();
                if (active >= 0 && items[active]) choose(items[active]); else if (items.length === 1) choose(items[0]);
                else if (!items.length) void load();
            } else if (e.key === 'Escape') {
                e.preventDefault();
                input.value = labelSelected();
                close();
            } else if (e.key === 'Tab') close();
        }, {signal});
        select.addEventListener('change', () => {
            input.value = labelSelected();
            input.disabled = select.disabled;
        }, {signal});
        select.addEventListener('lookup:reset', () => {
            close();
            items = [];
            input.value = labelSelected();
            input.disabled = select.disabled;
        }, {signal});
        select.form?.addEventListener('reset', () => requestAnimationFrame(() => {
            close();
            input.value = labelSelected();
        }), {signal});
        signal.addEventListener('abort', () => {
            clearTimeout(timer);
            search.cancel();
        }, {once: true});
    }
}
