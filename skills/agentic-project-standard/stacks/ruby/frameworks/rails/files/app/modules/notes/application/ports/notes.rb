# frozen_string_literal: true

module Notes
  module Application
    module Ports
      # Where notes are stored. The application depends on this contract, never on Active Record.
      #   add(body) -> Domain::Model::Note
      #   latest(limit) -> Array<Domain::Model::Note>
      module Notes
        def add(_body) = raise(NotImplementedError)
        def latest(_limit) = raise(NotImplementedError)
      end
    end
  end
end
