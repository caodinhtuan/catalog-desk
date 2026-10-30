import {numbers} from "../shared/number-format.ts";
import type {PageInitializer} from "../shared/types.ts";

export interface AppRuntime {
    initializers: PageInitializer[];
    pageController: AbortController | null;
    numbers: typeof numbers;

    refresh(): void;
}

export const app: AppRuntime = {
    initializers: [], pageController: null, numbers,
    refresh() {
        this.pageController?.abort();
        this.pageController = new AbortController();
        for (const initialize of this.initializers) {
            try {
                initialize(this.pageController.signal);
            } catch (error) {
                console.error("Page initialization failed", error);
            }
        }
    },
};
