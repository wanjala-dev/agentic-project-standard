# frozen_string_literal: true

require "test_helper"

# The module end to end against Postgres: routes, repository and the table's constraints.
class NotesApiTest < ActionDispatch::IntegrationTest
  test "health checks answer" do
    get "/healthz"

    assert_response :ok
    get "/readyz"

    assert_response :ok
  end

  test "creates and lists notes" do
    post "/api/notes", params: { body: "first note" }, as: :json

    assert_response :created
    get "/api/notes"

    assert_includes response.parsed_body.pluck("body"), "first note"
  end

  test "rejects an invalid note" do
    post "/api/notes", params: { body: "" }, as: :json

    assert_response :bad_request
    assert_equal "invalid_body", response.parsed_body["error"]
  end

  test "the database enforces the body length too" do
    record = Notes::Infrastructure::Repositories::NoteRecord.new(body: "")

    assert_raises(ActiveRecord::StatementInvalid) { record.save!(validate: false) }
  end
end
