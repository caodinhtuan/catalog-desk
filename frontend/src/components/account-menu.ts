export function initializeAccountMenu(signal: AbortSignal): void {
    for (const menu of document.querySelectorAll<HTMLDetailsElement>('[data-account-menu]')) {
        const trigger = menu.querySelector<HTMLElement>('summary');
        document.addEventListener('pointerdown', (event) => {
            if (event.target instanceof Node && !menu.contains(event.target)) menu.open = false;
        }, {signal});
        document.addEventListener('keydown', (event) => {
            if (event.key === 'Escape' && menu.open) {
                menu.open = false;
                trigger?.focus();
            }
        }, {signal});
    }
}
