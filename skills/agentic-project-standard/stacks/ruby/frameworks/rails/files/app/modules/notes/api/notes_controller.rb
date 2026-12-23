# frozen_string_literal: true

module Notes
  module Api
    # HTTP adapter: parse the request, call the use case, map the result. No storage or business rules.
    class NotesController < ApplicationController
      def index
        render json: service.latest.map { Mappers::NoteJson.call(it) }
      end

      def create
        result = service.add(params[:body])
        if result.ok?
          render json: Mappers::NoteJson.call(result.note), status: :created
        else
          render json: { error: result.error }, status: :bad_request
        end
      end

      private

      def service = Application::Providers::Default.service
    end
  end
end
