# frozen_string_literal: true

# Runtime contract (docs/runbooks/runtime.md): /healthz answers while the process is alive; /readyz once it
# can serve (the database answers).
class HealthController < ApplicationController
  def live
    render plain: "ok\n"
  end

  def ready
    ActiveRecord::Base.connection_pool.with_connection { it.select_value("SELECT 1") }
    render plain: "ok\n"
  rescue ActiveRecord::ActiveRecordError, PG::Error
    render plain: "database unavailable\n", status: :service_unavailable
  end
end
