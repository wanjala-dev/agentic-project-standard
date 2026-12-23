# frozen_string_literal: true

# Public API of the notes module. Other modules use only what this file names.
module Notes
  def self.service = Application::Providers::Default.service
end
