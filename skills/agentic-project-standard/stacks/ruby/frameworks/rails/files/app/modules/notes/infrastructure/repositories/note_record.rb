# frozen_string_literal: true

module Notes
  module Infrastructure
    module Repositories
      # The notes table, as Active Record sees it: an implementation detail of ActiveRecordNotes. Nothing
      # outside this module's repositories names it; everything else works with Domain::Model::Note.
      class NoteRecord < ApplicationRecord
        self.table_name = "notes"
      end
    end
  end
end
