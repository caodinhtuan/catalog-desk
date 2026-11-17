Feature: Workspace pages
  Business pages expose the operations granted to each role.

  Scenario Outline: Open a workspace page
    Given I am signed in as a "<role>"
    When I open the page "<path>"
    Then the page should display "<content>"

    Examples:
      | role    | path             | content             |
      | manager | /                | Recent orders       |
      | manager | /inventory       | Current stock       |
      | manager | /orders          | All orders          |
      | manager | /orders/new      | Create draft order  |
      | manager | /categories      | All Categories      |
      | manager | /categories/new  | Record information  |
      | manager | /brands          | All Brands          |
      | manager | /brands/new      | Record information  |
      | manager | /tags            | All Tags            |
      | manager | /tags/new        | Record information  |
      | manager | /products        | All Products        |
      | manager | /products/new    | Record information  |
      | manager | /customers       | All Customers       |
      | manager | /customers/new   | Record information  |
      | manager | /customer_addresses     | All Customer addresses|
      | manager | /customer_addresses/new | Record information  |
      | manager | /warehouses      | All Warehouses      |
      | manager | /warehouses/new  | Record information  |

  Scenario Outline: Complete catalog CRUD for a business resource
    Given I am signed in as a "manager"
    When I create a valid record in "<resource>"
    Then the new record should appear in the list
    When I edit the new record
    And I delete the new record

    Examples:
      | resource          |
      | categories        |
      | brands            |
      | tags              |
      | products          |
      | customers         |
      | customer_addresses|
      | warehouses        |

  Scenario: Save a product with its category, brand and tag
    Given I am signed in as a "manager"
    When I create a valid record in "products"
    Then the product should retain its selected category, brand and tag
    And the new record should appear in the list

  Scenario: Adjust stock from the inventory page
    Given I am signed in as a "manager"
    When I add five units to the seeded product stock
    Then the page should display "COF-001"
    And stock should show the adjustment result

  Scenario: Filter inventory to a warehouse and product
    Given I am signed in as a "manager"
    When I filter inventory by the seeded warehouse and product
    Then the inventory page should retain both filters

  Scenario: Create an order and preview its invoice
    Given I am signed in as a "manager"
    When I create a draft order for the seeded customer
    And I add the seeded product to the draft order
    Then the page should display "Tuan"
    And the page should display "Order items"
    When I preview the order invoice
    Then the page should display "Print / Save PDF"
    And the page should display "Coffee beans"

  Scenario: Show recent order activity on the overview
    Given I am signed in as a "manager"
    When I create a draft order for the seeded customer
    And I open the overview page
    Then the overview should link to the new order

  Scenario: Create a draft order with a new delivery address
    Given I am signed in as a "manager"
    When I create a draft order with a new delivery address for the seeded customer
    Then the order should keep the new delivery address

  Scenario: Update a draft order item quantity
    Given I am signed in as a "manager"
    When I create a draft order for the seeded customer
    And I add the seeded product to the draft order
    And I change the seeded product quantity to 3
    Then the order should show quantity 3

  Scenario: Filter orders by customer and status
    Given I am signed in as a "manager"
    When I create a draft order for the seeded customer
    And I filter orders for the seeded customer with status "draft"
    Then the page should display "Tuan"

  Scenario: Confirm and cancel an order with stock tracking
    Given I am signed in as a "manager"
    When I add five units to the seeded product stock
    And I create a draft order for the seeded customer
    And I add the seeded product to the draft order
    And I confirm the order
    Then the page should display "confirmed"
    When I cancel the order
    Then the page should display "cancelled"
    And stock should return to its pre-order level
