# frozen_string_literal: true

module Notes
  module Mappers
    # The wire format of a note: domain value in, JSON-ready hash out. No queries.
    module NoteJson
      def self.call(note) = { id: note.id, body: note.body, createdAt: note.created_at.iso8601(3) }
    end
  end
end
