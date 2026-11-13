export function initializeInvoicePreview(signal: AbortSignal): void {
    const dialog = document.querySelector<HTMLDialogElement>("#invoice-preview-dialog");
    const status = dialog?.querySelector<HTMLElement>("[data-invoice-preview-status]");
    const content = dialog?.querySelector<HTMLElement>("[data-invoice-preview-content]");
    const printButton = dialog?.querySelector<HTMLButtonElement>("[data-print-invoice-dialog]");
    if (!dialog || !status || !content || !printButton) return;

    let request: AbortController | null = null;

    document.addEventListener("click", (event) => {
        if (!(event.target instanceof Element)) return;
        const link = event.target.closest<HTMLAnchorElement>("a[data-invoice-preview]");
        if (!link || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;

        const url = new URL(link.href, window.location.href);
        if (url.origin !== window.location.origin || !dialog.isConnected) return;
        event.preventDefault();
        request?.abort();
        request = new AbortController();
        content.replaceChildren();
        printButton.hidden = true;
        status.textContent = dialog.dataset.loadingMessage ?? "";
        status.hidden = false;
        if (!dialog.open) dialog.showModal();

        void fetch(url, {credentials: "same-origin", headers: {Accept: "text/html"}, signal: request.signal})
            .then(async (response) => {
                const html = await response.text();
                if (!response.ok) throw new Error("Invoice preview request failed");
                const parsed = new DOMParser().parseFromString(html, "text/html");
                const invoice = parsed.querySelector<HTMLElement>(".invoice-sheet[data-invoice-status]");
                if (!invoice) throw new Error("Invoice preview is unavailable");
                content.append(document.importNode(invoice, true));
                status.textContent = "";
                status.hidden = true;
                printButton.hidden = false;
            })
            .catch((error: unknown) => {
                if (error instanceof DOMException && error.name === "AbortError") return;
                status.textContent = dialog.dataset.errorMessage ?? "";
                status.hidden = false;
            });
    }, {signal, capture: true});

    printButton.addEventListener("click", () => window.print(), {signal});
    dialog.addEventListener("close", () => {
        request?.abort();
        request = null;
        content.replaceChildren();
        status.textContent = "";
        status.hidden = true;
        printButton.hidden = true;
    }, {signal});
    signal.addEventListener("abort", () => request?.abort(), {once: true});

    // `closedby` is not available in every supported browser yet.
    if (!("closedBy" in HTMLDialogElement.prototype)) {
        const outside = (event: PointerEvent): boolean => {
            const rect = dialog.getBoundingClientRect();
            return event.clientX < rect.left || event.clientX > rect.right ||
                event.clientY < rect.top || event.clientY > rect.bottom;
        };
        let pressedOutside = false;
        dialog.addEventListener("pointerdown", (event) => {
            pressedOutside = outside(event);
        }, {signal});
        dialog.addEventListener("pointerup", (event) => {
            if (pressedOutside && outside(event)) dialog.close();
            pressedOutside = false;
        }, {signal});
        dialog.addEventListener("pointercancel", () => {
            pressedOutside = false;
        }, {signal});
    }
}
