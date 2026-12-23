# frozen_string_literal: true

require "test_helper"

# Use cases with a fake for the port: no database.
class NotesServiceTest < ActiveSupport::TestCase
  class FakeNotes
    include Notes::Application::Ports::Notes

    def initialize = @saved = []

    def add(body)
      Notes::Domain::Model::Note.new(id: @saved.size + 1, body:, created_at: Time.zone.at(0)).tap { @saved << it }
    end

    def latest(limit) = @saved.last(limit).reverse
  end

  setup { @service = Notes::Application::Service.new(notes: FakeNotes.new) }

  test "adds a note with a trimmed body" do
    assert_equal "hello", @service.add("  hello  ").note.body
  end

  test "rejects empty, oversized and non-string bodies" do
    ["", "   ", "x" * 2001, 42, nil].each do |bad|
      assert_equal :invalid_body, @service.add(bad).error
    end
  end

  test "clamps the page size" do
    3.times { @service.add("n#{it}") }

    assert_equal 1, @service.latest(0).size
    assert_equal 2, @service.latest(2).size
  end
end
