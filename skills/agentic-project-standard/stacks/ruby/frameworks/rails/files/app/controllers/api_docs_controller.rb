# frozen_string_literal: true

# The API contract, served: the OpenAPI document at /api/schema and Swagger UI at /api/docs. Swagger UI's
# files are swagger-ui-dist, fetched pinned and verified by scripts/swagger_ui.rb into vendor/swagger-ui/
# (by `scripts/check.sh install` locally, by a build stage in the image). The page loads nothing from another
# origin and carries a Content-Security-Policy that allows only its own files.
class ApiDocsController < ApplicationController
  VENDOR = Rails.root.join("vendor/swagger-ui")
  CONTRACT = Rails.root.join("config/openapi.json")
  ASSETS = { "swagger-ui.css" => "text/css", "swagger-ui-bundle.js" => "text/javascript",
             "favicon-32x32.png" => "image/png" }.freeze
  CSP = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; " \
        "base-uri 'self'; frame-ancestors 'self'"
  INITIALIZER = <<~JS
    window.addEventListener('load', function () {
      window.ui = SwaggerUIBundle({ url: '/api/schema', dom_id: '#swagger-ui', deepLinking: true, validatorUrl: null });
    });
  JS

  def schema
    render json: CONTRACT.read
  end

  def show
    response.headers["Content-Security-Policy"] = CSP
    render html: page(JSON.parse(CONTRACT.read).dig("info", "title")).html_safe # rubocop:disable Rails/OutputSafety -- the title is escaped
  end

  def initializer
    render plain: INITIALIZER, content_type: "text/javascript"
  end

  def asset
    type = ASSETS[params[:file]]
    return render(json: { error: "not_found" }, status: :not_found) unless type

    expires_in 1.hour, public: true
    send_file VENDOR.join(params[:file]), type: type, disposition: :inline
  end

  private

  def page(title)
    <<~HTML
      <!doctype html>
      <html lang="en">
        <head>
          <meta charset="utf-8">
          <meta name="viewport" content="width=device-width, initial-scale=1">
          <title>#{ERB::Util.html_escape(title)}</title>
          <link rel="stylesheet" href="/api/docs/swagger-ui.css">
          <link rel="icon" type="image/png" href="/api/docs/favicon-32x32.png">
        </head>
        <body>
          <div id="swagger-ui"></div>
          <script src="/api/docs/swagger-ui-bundle.js"></script>
          <script src="/api/docs/swagger-initializer.js"></script>
        </body>
      </html>
    HTML
  end
end
