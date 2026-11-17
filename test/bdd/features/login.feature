Feature: Login form validation
  Visitors should get clear feedback when required login details are missing.

  Scenario: Submit the form without an email address
    Given I open the login page
    When I submit the login form without an email address
    Then the response should ask me to enter my email address
