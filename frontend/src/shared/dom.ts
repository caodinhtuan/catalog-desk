import type {FormControl} from "./types.ts";

// Named form controls require a runtime check: a name can resolve to a radio list.
export function formField<T extends FormControl = HTMLInputElement>(form: HTMLFormElement, name: string): T | undefined {
    const value = form.elements.namedItem(name);
    return value instanceof HTMLInputElement || value instanceof HTMLSelectElement || value instanceof HTMLTextAreaElement ? value as T : undefined;
}

// HTML forms in this app submit scalar text values, not uploaded files.
export function formParameters(form: HTMLFormElement, submitter?: HTMLElement | null): URLSearchParams {
    const result = new URLSearchParams();
    for (const [key, value] of new FormData(form, submitter)) if (typeof value === "string") result.append(key, value);
    return result;
}
