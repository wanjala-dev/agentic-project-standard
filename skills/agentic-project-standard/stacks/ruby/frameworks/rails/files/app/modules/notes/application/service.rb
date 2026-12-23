# frozen_string_literal: true

module Notes
  module Application
    # The notes module's use cases. Adapters (HTTP, jobs) call these; they never touch storage.
    class Service
      Result = Data.define(:note, :error) do
        def ok? = error.nil?
      end

      def initialize(notes:)
        @notes = notes
      end

      def add(input)
        body = Domain::Model::Note.valid_body(input)
        return Result.new(note: nil, error: :invalid_body) if body.nil?

        Result.new(note: @notes.add(body), error: nil)
      end

      def latest(limit = 50)
        @notes.latest(limit.to_i.clamp(1, 100))
      end
    end
  end
end
