import {numbers} from "../shared/number-format.ts";
import {formField} from "../shared/dom.ts";
import type {FormControl} from "../shared/types.ts";
import {setButtonLabel} from "../shared/button.ts";

function hasOversizedPassword(control: FormControl): boolean {
    return control instanceof HTMLInputElement &&
        (control.type === 'password' || control.dataset.passwordField !== undefined) &&
        new TextEncoder().encode(control.value).length > 1024;
}

export function initializeForms(signal: AbortSignal): void {

    const dictionary: Record<string, string> = JSON.parse(document.body.dataset.validationMessages || "{}");
    const t = (key: string, values: Record<string, string | number | bigint> = {}) => Object.entries(values).reduce(
        (message, [name, value]) => message.replaceAll(`{${name}}`, String(value)), dictionary[key] || key
    );
    const controlsFor = (form: HTMLFormElement, includeDisabled = false): FormControl[] => [...form.querySelectorAll<FormControl>(".field input:not([type=hidden]), .field select, .field textarea")]
        .filter(control => (includeDisabled || !control.matches(':disabled')) && control.type !== "checkbox" && control.dataset.autocompleteInput === undefined);
    const fieldLabel = (control: FormControl) => {
        const label = (control._autocompleteInput || control).labels?.[0]?.textContent?.trim();
        return label?.endsWith('*') ? label.slice(0, -1).trim() : label || control.name;
    };

    function requiredMessage(control: FormControl, value: string): string {
        if (control.tagName === "SELECT" && !value && control._autocompleteInput?.value.trim()) return t("Select an option.");
        if (control.required && !value) return t(control.tagName === "SELECT" ? "Select an option." : "This field is required.");
        return "";
    }

    function passwordMessage(control: FormControl, form: HTMLFormElement): string {
        if (control.name === "confirm_password" && control.value !== formField(form, "new_password")?.value) return t("Passwords do not match.");
        if (control.name === "current_password" && !control.value) {
            const email = formField(form, "email");
            const changedEmail = email && email.value !== (form.dataset.currentEmail || email.defaultValue);
            if (changedEmail || formField(form, "new_password")?.value) return t("Enter your current password to change your email or password.");
        }
        return "";
    }

    function lengthMessage(control: FormControl): string {
        if ("minLength" in control && control.minLength > 0 && [...control.value].length < control.minLength) return t("Use at least {min} characters.", {min: control.minLength});
        if ("maxLength" in control && control.maxLength > 0 && [...control.value].length > control.maxLength) return t("Use at most {max} characters.", {max: control.maxLength});
        return "";
    }

    function numericMessage(control: FormControl, value: string): string {
        if (!(control instanceof HTMLInputElement)) return "";
        if (!/^-?\d+$/.test(value) || control.validity.badInput || control.validity.stepMismatch) return t("Enter a whole number.");
        const number = BigInt(value);
        if (control.name === "delta" && number === 0n) return t("Enter a nonzero quantity.");
        if (control.min !== "" && number < BigInt(control.min)) return t("Enter a number of at least {min}.", {min: control.min});
        if (control.max !== "" && number > BigInt(control.max)) return t("Enter a number no greater than {max}.", {max: control.max});
        return "";
    }

    function messageFor(control: FormControl, form: HTMLFormElement): string {
        const numeric = control.type === "number" || control.dataset.numberField !== undefined;
        const value = numeric ? numbers.raw(control.value).trim() : control.value.trim();
        const required = requiredMessage(control, value);
        if (required) return required;
        const password = passwordMessage(control, form);
        if (password) return password;
        if (!value) return "";
        if (hasOversizedPassword(control)) return t("Use at least 12 characters and at most 1,024 bytes.");
        if (control.type === "email" && control.validity.typeMismatch) return t("Enter a valid email address.");
        const length = lengthMessage(control);
        if (length) return length;
        if (["sku", "code"].includes(control.name) && !/^[A-Za-z0-9-]{3,32}$/.test(value)) return t("Use 3–32 uppercase letters, digits, or hyphens.");
        if (numeric) {
            const number = numericMessage(control, value);
            if (number) return number;
        }
        if (control.validity.patternMismatch) return t("Check the fields below before continuing.");
        return "";
    }

    function feedbackFor(control: FormControl): HTMLElement {
        const field = control.closest<HTMLElement>(".field")!;
        let feedback = field.querySelector<HTMLElement>(".field-error");
        if (!feedback) {
            feedback = document.createElement("small");
            feedback.className = "field-error";
            feedback.id = `error-${control.id || control.name}`;
            feedback.setAttribute("aria-live", "polite");
            control.closest(".control-wrap")?.after(feedback);
            if (!feedback.isConnected) control.after(feedback);
        }
        return feedback;
    }

    function showFieldError(control: FormControl, message: string) {
        const feedback = feedbackFor(control);
        feedback.textContent = message;
        feedback.hidden = !message;
        const described = new Set((control.getAttribute("aria-describedby") || "").split(/\s+/).filter(Boolean));
        if (message) {
            control.setAttribute("aria-invalid", "true");
            described.add(feedback.id);
        } else {
            control.removeAttribute("aria-invalid");
            described.delete(feedback.id);
        }
        const proxy = control._autocompleteInput;
        if (proxy) {
            if (message) proxy.setAttribute("aria-invalid", "true");
            else proxy.removeAttribute("aria-invalid");
            if (described.size) proxy.setAttribute("aria-describedby", [...described].join(" "));
            else proxy.removeAttribute("aria-describedby");
        }
        if (described.size) control.setAttribute("aria-describedby", [...described].join(" "));
        else control.removeAttribute("aria-describedby");
    }

    function updateSummary(form: HTMLFormElement, show = false) {
        const summary = form.querySelector<HTMLElement>("[data-validation-summary]");
        if (!summary) return;
        const invalid = controlsFor(form).filter(control => control.getAttribute("aria-invalid") === "true");
        if (!invalid.length) {
            summary.hidden = true;
            return;
        }
        if (show) summary.hidden = false;
        const list = summary.querySelector<HTMLElement>("[data-validation-links]")!;
        list.replaceChildren();
        for (const control of invalid) {
            const item = document.createElement("li");
            const link = document.createElement("a");
            link.href = `#${control.id}`;
            link.dataset.errorTarget = control.id;
            link.textContent = `${fieldLabel(control)} · ${feedbackFor(control).textContent}`;
            item.append(link);
            list.append(item);
        }
        summary.querySelector<HTMLElement>("[data-validation-description]")!.textContent = t("Fix {count} fields before continuing.", {count: invalid.length});
    }

    const confirmationForms = [...document.querySelectorAll<HTMLFormElement>("[data-confirmation-form]")];

    function syncConfirmation(form: HTMLFormElement) {
        form.querySelector<HTMLButtonElement>("[data-confirm-submit]")!.disabled = !form.querySelector<HTMLInputElement>("[data-confirmation]")!.checked;
    }

    for (const form of confirmationForms) {
        syncConfirmation(form);
        form.querySelector<HTMLInputElement>("[data-confirmation]")!.addEventListener("change", () => syncConfirmation(form));
        form.addEventListener("submit", event => {
            if (!form.querySelector<HTMLInputElement>("[data-confirmation]")!.checked) {
                event.preventDefault();
                syncConfirmation(form);
                form.querySelector<HTMLInputElement>("[data-confirmation]")!.focus();
            }
        });
    }

    for (const form of document.querySelectorAll<HTMLFormElement>('form[method="post"]')) {
        // Bind controls that can be enabled later, including the inline delivery fieldset.
        const controls = controlsFor(form, true);
        if (!controls.length) continue;
        form.noValidate = true;
        for (const control of controls) {
            const field = control.closest<HTMLElement>(".field")!;
            if (!control.closest(".control-wrap")) {
                const wrapper = document.createElement("div");
                wrapper.className = "control-wrap";
                control.before(wrapper);
                wrapper.append(control);
                const icon = document.createElement("span");
                icon.className = "field-state-icon";
                icon.setAttribute("aria-hidden", "true");
                icon.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><circle cx="12" cy="12" r="9"/><path d="M12 7v6m0 3v1"/></svg>';
                wrapper.append(icon);
            }
            if (control.getAttribute("aria-invalid") === "true") {
                field.dataset.touched = "true";
                control.dataset.serverValue = control.value;
                control.dataset.serverMessage = feedbackFor(control).textContent.trim();
            }
            const validate = () => {
                if (control.matches(':disabled')) return;
                let message = messageFor(control, form);
                if (!message && control.dataset.serverMessage && control.value === control.dataset.serverValue) message = control.dataset.serverMessage;
                showFieldError(control, message);
                updateSummary(form);
            };
            control.addEventListener("blur", () => {
                field.dataset.touched = "true";
                validate();
            });
            control.addEventListener("input", () => {
                // Server errors can depend on several fields (for example email/password).
                // Once input changes, clear that response's errors and recheck locally.
                for (const other of controls) {
                    if (!other.matches(':disabled') && other.dataset.serverMessage) {
                        delete other.dataset.serverMessage;
                        showFieldError(other, messageFor(other, form));
                    }
                }
                if (field.dataset.touched || form.dataset.submitted) validate();
                updateSummary(form);
            });
            control.addEventListener("change", () => {
                field.dataset.touched = "true";
                validate();
            });
        }
        form.addEventListener("submit", event => {
            form.dataset.submitted = "true";
            const enabled = controlsFor(form);
            for (const control of enabled) {
                const server = control.value === control.dataset.serverValue ? control.dataset.serverMessage : "";
                showFieldError(control, messageFor(control, form) || server || "");
            }
            const first = enabled.find(control => control.getAttribute("aria-invalid") === "true");
            updateSummary(form, true);
            if (first) {
                event.preventDefault();
                (first._autocompleteInput || first).focus();
                (first._autocompleteInput || first).scrollIntoView({block: "center", behavior: "instant"});
                return;
            }
            for (const button of form.querySelectorAll<HTMLButtonElement>('button:not([type="button"])')) {
                button.setAttribute("aria-busy", "true");
                button.dataset.originalLabel = button.textContent.trim();
                setButtonLabel(button, t(form.getAttribute("action") === "/login" ? "Signing in…" : "Saving…"));
            }
        });
    }

    document.addEventListener("click", event => {
        if (!(event.target instanceof Element)) return;
        const link = event.target.closest<HTMLElement>("[data-error-target]");
        if (!link) return;
        const control = document.getElementById(link.dataset.errorTarget ?? "");
        if (control) {
            event.preventDefault();
            (control._autocompleteInput || control).focus();
            (control._autocompleteInput || control).scrollIntoView({block: "center", behavior: "instant"});
        }
    }, {signal});
    window.addEventListener("pageshow", () => {
        confirmationForms.forEach(syncConfirmation);
        for (const button of document.querySelectorAll<HTMLButtonElement>('button[aria-busy="true"]')) {
            button.removeAttribute("aria-busy");
            if (button.dataset.originalLabel) setButtonLabel(button, button.dataset.originalLabel);
        }
    }, {signal});
}
