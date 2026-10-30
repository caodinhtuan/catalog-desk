export function initializePermissionGroups(signal: AbortSignal): void {
    for (const group of document.querySelectorAll<HTMLElement>('[data-permission-group]')) {
        const toggle = group.querySelector<HTMLInputElement>('[data-permission-select-all]');
        const counter = group.querySelector<HTMLElement>('[data-permission-count]');
        const permissions = [...group.querySelectorAll<HTMLInputElement>('[data-permission-item]')];
        if (!toggle || !counter) continue;
        const editable = permissions.filter(input => !input.disabled);
        function update(): void {
            const selected = permissions.filter(input => input.checked).length;
            toggle!.checked = permissions.length > 0 && selected === permissions.length;
            toggle!.indeterminate = selected > 0 && selected < permissions.length;
            toggle!.disabled = editable.length === 0;
            counter!.textContent = `${selected} / ${permissions.length}`;
        }
        toggle.addEventListener('change', () => {
            for (const input of editable) input.checked = toggle.checked;
            update();
        }, {signal});
        for (const input of permissions) input.addEventListener('change', update, {signal});
        update();
    }
}
