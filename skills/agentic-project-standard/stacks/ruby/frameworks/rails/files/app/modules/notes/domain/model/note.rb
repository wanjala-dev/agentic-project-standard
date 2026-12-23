# frozen_string_literal: true

module Notes
  module Domain
    module Model
      # A note as the rest of the system sees it: plain data, no Active Record.
      Note = Data.define(:id, :body, :created_at) do
        const_set(:MAX_BODY_LENGTH, 2000)

        # Business rule: a body is 1..2000 characters after trimming. Returns the clean body, or nil.
        def self.valid_body(input)
          return nil unless input.is_a?(String)

          body = input.strip
          body.length.between?(1, self::MAX_BODY_LENGTH) ? body : nil
        end
      end
    end
  end
end
