Feature: Account access
  Visitors can register and sign in; new viewers are shown their current access.

  Scenario: Register and sign in as a viewer
    Given I open the registration page
    When I register a new viewer account
    Then the account should be ready for sign in
    When I sign in with the new account
    Then I should reach an account landing page
