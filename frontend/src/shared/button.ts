type ButtonIcon = 'chevron-down' | 'chevron-right' | 'refresh';

const iconPaths: Record<ButtonIcon, string> = {
    'chevron-down': 'm6 9 6 6 6-6',
    'chevron-right': 'm9 6 6 6-6 6',
    refresh: 'M20 7v5h-5M4 17v-5h5M5 7a8 8 0 0 1 13-2l2 2M4 17l2 2a8 8 0 0 0 13-2',
};

// Build only code-owned SVG paths; labels always remain escaped text nodes.
export function buttonIcon(name: ButtonIcon): SVGSVGElement {
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    for (const [attribute, value] of Object.entries({
        'aria-hidden': 'true', width: '18', height: '18', viewBox: '0 0 24 24', fill: 'none',
        stroke: 'currentColor', 'stroke-width': '1.7', 'stroke-linecap': 'round', 'stroke-linejoin': 'round',
        class: 'shrink-0',
    })) svg.setAttribute(attribute, value);
    const path = document.createElementNS(ns, 'path');
    path.setAttribute('d', iconPaths[name]);
    svg.append(path);
    return svg;
}

export function setActionButton(button: HTMLButtonElement, label: string, icon: ButtonIcon): void {
    button.replaceChildren(buttonIcon(icon), document.createTextNode(label));
}

// Change the busy label without discarding the button's icon or its event listeners.
export function setButtonLabel(button: HTMLButtonElement, text: string): void {
    let label = button.querySelector<HTMLElement>('[data-button-label]');
    if (!label) {
        label = document.createElement('span');
        label.dataset.buttonLabel = '';
        for (let index = button.childNodes.length - 1; index >= 0; index--) {
            const child = button.childNodes[index];
            if (!(child instanceof SVGElement)) label.prepend(child);
        }
        button.append(label);
    }
    label.textContent = text;
}
