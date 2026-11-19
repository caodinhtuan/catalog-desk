import {type LookupItem, LookupSearch} from './remote-lookup.ts';
import {setActionButton} from '../shared/button.ts';

interface RemoteAutocompleteState {
    items: LookupItem[];
    active: number;
    cursor: string;
    query: string;
}

interface RemoteAutocompleteActions {
    state: RemoteAutocompleteState;
    input: HTMLInputElement;
    list: HTMLElement;
    selectedLabel: () => string;
    search: LookupSearch;
    timer: {current?: ReturnType<typeof setTimeout>};
    load: (next?: string) => Promise<void>;
    choose: (item: LookupItem) => void;
    close: () => void;
}

function prepareRemoteAutocompleteOpen(
    input: HTMLInputElement,
    list: HTMLElement,
    selectedLabel: () => string,
    search: LookupSearch,
    timer: {current?: ReturnType<typeof setTimeout>},
): string {
    search.cancel();
    clearTimeout(timer.current);
    list.hidden = false;
    input.setAttribute('aria-expanded', 'true');
    const bounds = input.getBoundingClientRect();
    list.dataset.placement = window.innerHeight - bounds.bottom < 250 && bounds.top > 250 ? 'top' : 'bottom';
    return input.value === selectedLabel() ? '' : input.value;
}

function highlightRemoteOption(index: number, list: HTMLElement, input: HTMLInputElement): void {
    list.querySelectorAll<HTMLButtonElement>('[role="option"]').forEach((button, buttonIndex) => {
        button.dataset.active = String(buttonIndex === index);
        if (buttonIndex === index) {
            input.setAttribute('aria-activedescendant', button.id);
            button.scrollIntoView({block: 'nearest'});
        }
    });
}

function openRemoteAutocomplete(actions: RemoteAutocompleteActions): void {
    actions.state.items = [];
    actions.state.active = -1;
    actions.state.query = prepareRemoteAutocompleteOpen(
        actions.input, actions.list, actions.selectedLabel, actions.search, actions.timer,
    );
    void actions.load();
}

function moveRemoteAutocompleteActive(event: KeyboardEvent, actions: RemoteAutocompleteActions): void {
    const {state, input, list} = actions;
    event.preventDefault();
    if (list.hidden) {
        openRemoteAutocomplete(actions);
        return;
    }
    if (!state.items.length) return;
    let next: number;
    if (state.active < 0) next = event.key === 'ArrowDown' ? 0 : state.items.length - 1;
    else {
        const step = event.key === 'ArrowDown' ? 1 : -1;
        next = (state.active + step + state.items.length) % state.items.length;
    }
    state.active = next;
    highlightRemoteOption(state.active, list, input);
}

function selectRemoteAutocompleteItem(actions: RemoteAutocompleteActions): void {
    const {state, list, load, choose} = actions;
    if (list.hidden) return;
    if (state.active >= 0 && state.items[state.active]) choose(state.items[state.active]);
    else if (state.items.length === 1) choose(state.items[0]);
    else if (!state.items.length) void load();
}

function handleRemoteAutocompleteKeydown(event: KeyboardEvent, actions: RemoteAutocompleteActions): void {
    switch (event.key) {
        case 'ArrowDown':
        case 'ArrowUp':
            moveRemoteAutocompleteActive(event, actions);
            break;
        case 'PageDown':
            if (!actions.list.hidden && actions.state.cursor) {
                event.preventDefault();
                void actions.load(actions.state.cursor);
            }
            break;
        case 'Enter':
            event.preventDefault();
            selectRemoteAutocompleteItem(actions);
            break;
        case 'Escape':
            event.preventDefault();
            actions.input.value = actions.selectedLabel();
            actions.close();
            break;
        case 'Tab':
            actions.close();
            break;
    }
}

export function initializeRemoteAutocomplete(signal: AbortSignal): void {
    const messages: Record<string, string> = JSON.parse(document.body.dataset.validationMessages || '{}');
    const t = (key: string) => messages[key] || key;
    for (const select of document.querySelectorAll<HTMLSelectElement>('select[data-lookup-url]')) {
        if (select._autocompleteInput) continue;
        const wrapper = select.closest('.control-wrap');
        if (!wrapper) continue;
        const search = new LookupSearch(signal);
        const timer: {current?: ReturnType<typeof setTimeout>} = {};
        const state: RemoteAutocompleteState = {items: [], active: -1, cursor: '', query: ''};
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
            clearTimeout(timer.current);
            search.cancel();
            list.hidden = true;
            input.setAttribute('aria-expanded', 'false');
            input.removeAttribute('aria-activedescendant');
            state.active = -1;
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
            state.items = [...fixed().filter(o => o.value || !select.required).map(o => ({
                id: o.value,
                label: o.textContent?.trim() || ''
            })), ...page];
            state.cursor = next;
            state.active = -1;
            list.replaceChildren();
            state.items.forEach((item, index) => {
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
            if (state.cursor) {
                const more = document.createElement('button');
                more.type = 'button';
                more.className = 'autocomplete-option';
                setActionButton(more, t('Load more'), 'chevron-down');
                more.addEventListener('pointerdown', e => e.preventDefault(), {signal});
                more.addEventListener('click', () => void load(state.cursor), {signal});
                list.append(more);
            }
            list.removeAttribute('aria-busy');
        }

        async function load(next = '') {
            state.items = [];
            state.active = -1;
            input.removeAttribute('aria-activedescendant');
            const url = new URL(select.dataset.lookupUrl!, location.href);
            url.searchParams.set('q', state.query);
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
                for (let index = select.options.length - 1; index >= 0; index--) {
                    const option = select.options[index];
                    if (!keep.has(option)) option.remove();
                }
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

        const actions: RemoteAutocompleteActions = {
            state, input, list, selectedLabel: labelSelected, search, timer, load, choose, close,
        };

        input.addEventListener('focus', () => openRemoteAutocomplete(actions), {signal});
        input.addEventListener('click', () => {
            if (list.hidden) openRemoteAutocomplete(actions);
        }, {signal});
        input.addEventListener('input', () => {
            if (input.value !== labelSelected()) {
                select.value = '';
                select.dispatchEvent(new Event('input', {bubbles: true}));
            }
            state.items = [];
            state.active = -1;
            state.query = prepareRemoteAutocompleteOpen(input, list, labelSelected, search, timer);
            list.replaceChildren();
            status('Loading…');
            timer.current = setTimeout(() => void load(), 250);
        }, {signal});
        input.addEventListener('blur', () => {
            close();
            input.value = labelSelected();
            select.dispatchEvent(new Event('blur'));
        }, {signal});
        input.addEventListener('keydown', event => handleRemoteAutocompleteKeydown(event, actions), {signal});
        select.addEventListener('change', () => {
            input.value = labelSelected();
            input.disabled = select.disabled;
        }, {signal});
        select.addEventListener('lookup:reset', () => {
            close();
            state.items = [];
            input.value = labelSelected();
            input.disabled = select.disabled;
        }, {signal});
        select.form?.addEventListener('reset', () => requestAnimationFrame(() => {
            close();
            input.value = labelSelected();
        }), {signal});
        signal.addEventListener('abort', () => {
            clearTimeout(timer.current);
            search.cancel();
        }, {once: true});
    }
}
