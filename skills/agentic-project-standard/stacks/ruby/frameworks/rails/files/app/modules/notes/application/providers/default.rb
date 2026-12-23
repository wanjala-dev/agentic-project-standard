# frozen_string_literal: true

module Notes
  module Application
    module Providers
      # Composition root: the only place in application/ that may name infrastructure.
      module Default
        def self.service = Service.new(notes: Infrastructure::Repositories::ActiveRecordNotes.new)
      end
    end
  end
end
