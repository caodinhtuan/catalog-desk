import type {AppRuntime} from "./app/runtime.ts";

declare global {
    interface Window {
        CatalogDesk: AppRuntime;
    }

    interface HTMLElement {
        _autocompleteInput?: HTMLInputElement;
    }

    interface HTMLInputElement {
        composing?: boolean;
    }
}
export {};
