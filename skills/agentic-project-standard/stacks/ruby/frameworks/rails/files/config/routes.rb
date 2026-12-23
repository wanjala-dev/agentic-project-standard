# frozen_string_literal: true

Rails.application.routes.draw do
  get "healthz", to: "health#live"
  get "readyz", to: "health#ready"

  scope "api" do
    resources :notes, only: %i[index create], controller: "notes/api/notes"
  end
end
