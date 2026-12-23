# frozen_string_literal: true

Rails.application.routes.draw do
  get "healthz", to: "health#live"
  get "readyz", to: "health#ready"

  scope "api" do
    resources :notes, only: %i[index create], controller: "notes/api/notes"

    # The API contract (config/openapi.json) and Swagger UI; every other route here is in the contract.
    get "schema", to: "api_docs#schema"
    get "docs", to: "api_docs#show"
    get "docs/swagger-initializer.js", to: "api_docs#initializer"
    get "docs/:file", to: "api_docs#asset", constraints: { file: /[\w.-]+/ }, format: false
  end
end
