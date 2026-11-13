import {initializeRemoteAutocomplete} from "./components/remote-autocomplete.ts";
import {app} from "./app/runtime.ts";
import {startNavigation} from "./app/navigation.ts";
import {initializeOrderFilters} from "./components/order-filters.ts";
import {initializeOrderAddress} from "./components/order-address.ts";
import {initializeAutocomplete} from "./components/autocomplete.ts";
import {initializeTags} from "./components/tags.ts";
import {initializeSidebar} from "./components/sidebar.ts";
import {initializeNumbers} from "./components/numbers.ts";
import {initializePagination} from "./components/pagination.ts";
import {initializeOrderItems} from "./components/order-items.ts";
import {initializeOrderProductDialog} from "./components/order-product-dialog.ts";
import {initializePasswords} from "./components/passwords.ts";
import {initializeInventoryFilters} from "./components/inventory-filters.ts";
import {initializePermissionGroups} from "./components/permission-groups.ts";
import {initializeForms} from "./components/forms.ts";
import {initializeAccountMenu} from "./components/account-menu.ts";
import {initializeInvoicePreview} from "./invoice-preview.ts";

// Component order matters: validation uses autocomplete proxies and number formatting.
app.initializers.push(initializeOrderFilters, initializeOrderAddress, initializeAutocomplete, initializeRemoteAutocomplete, initializeTags, initializeSidebar, initializeAccountMenu, initializeNumbers, initializeOrderItems, initializeOrderProductDialog, initializeForms, initializePermissionGroups, initializeInventoryFilters, initializePasswords, initializePagination, initializeInvoicePreview);
window.CatalogDesk = app;
startNavigation();
