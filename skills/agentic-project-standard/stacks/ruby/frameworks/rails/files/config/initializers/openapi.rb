# frozen_string_literal: true

# The API contract (config/openapi.json), enforced with committee. Every request is checked against it
# before a controller sees it: a path or method it doesn't list is a 404, anything else it doesn't allow a
# 400, as JSON in the contract's Error shape. In the test environment every response is checked too and a
# mismatch raises, so the contract and the code can't drift apart. Change the contract first, in the same
# change as the code. The routes that serve the contract itself (ApiDocsController) aren't part of it.
require "committee"

# Committee's errors in the contract's Error shape ({"error": code, "message": ...}).
class ContractError < Committee::ValidationError
  CODES = { "bad_request" => "invalid_request" }.freeze

  def error_body = { error: CODES.fetch(id.to_s, id.to_s), message: message }
end

Rails.application.configure do
  contract = Rails.root.join("config/openapi.json").to_s
  checked = ->(request) { !request.path.start_with?("/api/docs", "/api/schema") }
  config.middleware.use Committee::Middleware::RequestValidation,
                        schema_path: contract, strict: true, strict_reference_validation: true,
                        accept_request_filter: checked, error_class: ContractError
  if Rails.env.test?
    config.middleware.use Committee::Middleware::ResponseValidation,
                          schema_path: contract, strict: true, strict_reference_validation: true, raise: true,
                          validate_success_only: false, accept_request_filter: checked
  end
end
