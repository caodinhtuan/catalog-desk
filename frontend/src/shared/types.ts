export type PageInitializer = (signal: AbortSignal) => void;
export type Theme = "light" | "dark";
export type FormControl = HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement;

export interface ScrollPosition {
    top: number;
    left: number;
}

export interface ScrollState {
    main: ScrollPosition | null;
    tables: ScrollPosition[];
}

export interface NavigationOptions {
    method?: "GET" | "POST";
    body?: URLSearchParams;
    form?: HTMLFormElement;
    pop?: boolean;
    state?: { catalogScroll?: ScrollState };
}
