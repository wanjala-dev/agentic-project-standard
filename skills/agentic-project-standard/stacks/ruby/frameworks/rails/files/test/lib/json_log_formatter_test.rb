# frozen_string_literal: true

require "test_helper"
require_relative "../../lib/json_log_formatter"

class JsonLogFormatterTest < ActiveSupport::TestCase
  test "writes one JSON object per line, with tags as a field" do
    io = StringIO.new
    logger = ActiveSupport::TaggedLogging.new(ActiveSupport::Logger.new(io, formatter: JsonLogFormatter.new))
    logger.tagged("req-1") { logger.info("hello") }
    line = JSON.parse(io.string)

    assert_equal({ "level" => "info", "message" => "hello", "tags" => ["req-1"] }, line.except("time"))
  end

  test "formats exceptions and other objects" do
    out = JsonLogFormatter.new.call("ERROR", Time.zone.now, "app", RuntimeError.new("boom"))

    assert_equal "RuntimeError: boom", JSON.parse(out)["message"]
    assert_equal "{a: 1}", JSON.parse(JsonLogFormatter.new.call("INFO", Time.zone.now, nil, { a: 1 }))["message"]
  end
end
