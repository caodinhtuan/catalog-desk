export function initializeTags(_signal: AbortSignal): void {
    for (const picker of document.querySelectorAll<HTMLElement>('[data-tag-picker]')) {
        const search = picker.querySelector<HTMLInputElement>('[data-tag-search]');
        if (!search) continue;
        search.hidden = false;
        const options = [...picker.querySelectorAll<HTMLElement>('[data-tag-option]')];
        search.addEventListener('input', () => {
            const query = search.value.trim().toLocaleLowerCase();
            let count = 0;
            for (const option of options) {
                option.hidden = !(option.textContent ?? '').toLocaleLowerCase().includes(query);
                if (!option.hidden) count++;
            }
            const empty = picker.querySelector<HTMLElement>('[data-tag-empty]');
            if (empty) empty.hidden = count > 0;
        });
    }
}
