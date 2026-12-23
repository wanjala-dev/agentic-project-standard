# frozen_string_literal: true

require "test_helper"

# The API contract is served and enforced: the OpenAPI document, Swagger UI with no CDN, and every route
# documented. (In tests every response is checked against the contract: config/initializers/openapi.rb.)
class ApiDocsTest < ActionDispatch::IntegrationTest
  test "the schema is OpenAPI 3 and named after the project" do
    get "/api/schema"

    assert_response :ok
    assert_match(/\A3\./, response.parsed_body["openapi"])
    assert_equal "__PROJECT_NAME__ API", response.parsed_body.dig("info", "title")
  end

  test "the docs page references only the app's own files" do
    get "/api/docs"

    assert_response :ok
    assert_includes response.headers["Content-Security-Policy"], "default-src 'self'"
    assert_no_match %r{https?://}, response.body, "the page references no other origin"
  end

  test "the docs page's assets are served by the app" do
    assert_path_exists ApiDocsController::VENDOR.join("swagger-ui-bundle.js"), "run: ruby scripts/swagger_ui.rb"
    get "/api/docs"
    assets = response.body.scan(/(?:src|href)="([^"]+)"/).flatten

    assert_includes assets, "/api/docs/swagger-ui-bundle.js"
    assets.each do |asset|
      get asset

      assert_equal [200, true], [response.status, response.body.present?], asset
    end
  end

  test "only Swagger UI's listed files are served" do
    get "/api/docs/.pin"

    assert_response :not_found
  end

  test "a path outside the contract is a 404" do
    get "/api/nope"

    assert_response :not_found
    assert_equal "not_found", response.parsed_body["error"]
  end

  test "a body outside the contract is a 400" do
    post "/api/notes", params: { text: "wrong field" }, as: :json

    assert_response :bad_request
    assert_equal "invalid_request", response.parsed_body["error"]
  end

  test "every route is in the contract and every operation is routed" do
    routed = Rails.application.routes.routes.filter_map do |route|
      next if route.verb.blank? || route.defaults[:controller] == "api_docs"

      [route.path.spec.to_s.delete_suffix("(.:format)").gsub(/:(\w+)/, '{\1}'), route.verb.downcase]
    end
    contract = JSON.parse(ApiDocsController::CONTRACT.read)["paths"]
    documented = contract.flat_map { |path, item| item.keys.map { [path, it] } }

    assert_empty routed - documented, "routes missing from config/openapi.json"
    assert_empty documented - routed, "operations in config/openapi.json with no route"
  end
end
