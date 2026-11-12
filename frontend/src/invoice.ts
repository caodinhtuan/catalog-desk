// Standalone invoice pages deliberately do not start the admin SPA runtime.
const printButton = document.querySelector<HTMLButtonElement>('[data-print-invoice]');
if (printButton) {
    printButton.hidden = false;
    printButton.addEventListener('click', () => window.print());
}
