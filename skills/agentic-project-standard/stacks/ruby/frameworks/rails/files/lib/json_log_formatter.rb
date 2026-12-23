# frozen_string_literal: true

require "json"
require "logger"

# One JSON object per log line on stdout (docs/runbooks/runtime.md), so the platform can parse and search
# logs. Tags from config.log_tags (the request ID) become a field instead of a "[...]" message prefix.
class JsonLogFormatter < Logger::Formatter
  def call(severity, time, progname, msg)
    tags = respond_to?(:current_tags) ? current_tags : []
    message = text(msg)
    tags.each { message = message.delete_prefix("[#{it}] ") }
    line = { time: time.utc.iso8601(3), level: severity.downcase, message: }
    line[:progname] = progname if progname
    line[:tags] = tags unless tags.empty?
    "#{JSON.generate(line)}\n"
  end

  private

  def text(msg)
    case msg
    when String then msg
    when Exception then "#{msg.class}: #{msg.message}"
    else msg.inspect
    end
  end
end
