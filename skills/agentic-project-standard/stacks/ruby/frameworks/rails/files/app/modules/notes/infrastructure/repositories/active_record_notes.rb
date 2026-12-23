# frozen_string_literal: true

module Notes
  module Infrastructure
    module Repositories
      # The Notes port on Active Record: maps records to domain values at the boundary.
      class ActiveRecordNotes
        include Application::Ports::Notes

        def add(body)
          to_note(NoteRecord.create!(body:))
        end

        def latest(limit)
          NoteRecord.order(id: :desc).limit(limit).map { to_note(it) }
        end

        private

        def to_note(record) = Domain::Model::Note.new(id: record.id, body: record.body, created_at: record.created_at)
      end
    end
  end
end
