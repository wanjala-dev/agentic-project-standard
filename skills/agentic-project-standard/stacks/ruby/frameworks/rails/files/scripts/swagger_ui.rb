# frozen_string_literal: true

# Fetch Swagger UI's files (the swagger-ui-dist npm package) into vendor/swagger-ui/, verified.
#
#   ruby scripts/swagger_ui.rb [dest]     (default: vendor/swagger-ui; scripts/check.sh install runs it)
#
# The version and its integrity hash are pinned below, the one place they live: the tarball's SHA-512 must
# equal the npm registry's `dist.integrity` for that version, or nothing is written. The image build runs
# this in a build stage (Dockerfile), so the runtime image gets the files and none of the fetching. The
# result is gitignored; a matching copy is left alone. Only the standard library is used.
#
# To bump: set VERSION, then INTEGRITY to the output of
#   curl -s https://registry.npmjs.org/swagger-ui-dist/<VERSION> | jq -r .dist.integrity
# Swagger UI is Apache-2.0; its LICENSE and NOTICE are kept beside the files, and its package.json, so image
# scanners (trivy) see the package and version and check them for known vulnerabilities.
require "digest"
require "fileutils"
require "net/http"
require "rubygems/package"
require "stringio"
require "tmpdir"
require "zlib"

module SwaggerUi
  VERSION = "5.36.0"
  INTEGRITY = "sha512-Lt6/Kb0gXmLdiabLhvso4VdJP9V7qJWB0zh0gzeXUV3+CMOTzMmvpJRSXN7EAjfwixwmoi9ezDbLHiexC7lA9A=="
  URL = URI("https://registry.npmjs.org/swagger-ui-dist/-/swagger-ui-dist-#{VERSION}.tgz")
  FILES = %w[
    swagger-ui-bundle.js swagger-ui.css favicon-32x32.png LICENSE NOTICE swagger-ui-bundle.js.LICENSE.txt package.json
  ].freeze
  STAMP = ".pin" # what a copy was fetched as; a different pin or file list fetches again
  PIN = [INTEGRITY, *FILES].join(" ")

  def self.fetch(dest)
    return if File.file?(File.join(dest, STAMP)) && File.read(File.join(dest, STAMP)).strip == PIN

    install(verified(download), dest)
    puts "  fetched swagger-ui-dist #{VERSION} (verified) into #{dest}"
  end

  def self.verified(data)
    got = "sha512-#{[Digest::SHA512.digest(data)].pack('m0')}"
    abort "swagger-ui: INTEGRITY MISMATCH for #{URL} (expected #{INTEGRITY}, got #{got})" unless got == INTEGRITY
    data
  end

  def self.install(data, dest)
    FileUtils.mkdir_p(File.dirname(dest))
    staging = Dir.mktmpdir(".swagger-ui-", File.dirname(dest))
    File.chmod(0o755, staging) # mktmpdir makes it owner-only; the app may run as another user
    extract(data, staging)
    File.write(File.join(staging, ".gitignore"), "*\n") # fetched, never committed
    File.write(File.join(staging, STAMP), "#{PIN}\n")
    FileUtils.rm_rf(dest)
    File.rename(staging, dest)
  end

  def self.download
    Net::HTTP.start(URL.host, URL.port, use_ssl: true, open_timeout: 15, read_timeout: 60) do |http|
      response = http.get(URL.path)
      abort "swagger-ui: GET #{URL} answered #{response.code}" unless response.is_a?(Net::HTTPOK)
      response.body
    end
  end

  def self.extract(data, dir)
    missing = FILES.dup
    Gem::Package::TarReader.new(Zlib::GzipReader.new(StringIO.new(data))) do |tar|
      tar.each do |entry|
        name = entry.full_name.delete_prefix("package/")
        File.binwrite(File.join(dir, name), entry.read) if entry.file? && missing.delete(name)
      end
    end
    abort "swagger-ui: missing from the package: #{missing.join(', ')}" unless missing.empty?
  end
end

SwaggerUi.fetch(ARGV[0] || File.expand_path("../vendor/swagger-ui", __dir__))
