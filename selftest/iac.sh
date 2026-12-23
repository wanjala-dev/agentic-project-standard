# shellcheck shell=bash
# Sourced by selftest/run.sh: the `iac` section (--iac opentofu). Keyless: no AWS credentials are set or
# needed, nothing is planned against or applied to a real account, and no AWS emulator is used. The gate
# downloads the pinned tofu, trivy and the AWS provider, so it needs network.

# plant_id <description> <finding> <file> <content> <check command...>: like plant, and the output must
# name the finding, so a failure for some other reason (a broken file, a missing tool) doesn't count.
plant_id() {
  local desc="$1" id="$2" file="$3" content="$4"; shift 4
  mkdir -p "$(dirname "$file")"; printf '%s\n' "$content" > "$file"
  if quiet "$@"; then bad "$desc (not caught)"
  elif grep -qF -- "$id" "$tmp/last.log"; then ok "$desc ($id)"
  else bad "$desc (failed, but without $id)"; show_log; fi
  rm -f "$file"
}

section_iac() {
  echo "== iac: --iac opentofu (keyless: no AWS credentials, nothing applied)"
  local t; for t in curl git python3 jq; do command -v "$t" >/dev/null 2>&1 || { skip "iac ($t not installed)"; return; }; done
  local p="$tmp/iac" f okf=true P="scripts/check.sh policy" acct
  acct=$(printf '2%.0s' 1 2 3 4 5 6 7 8 9 10 11 12)   # a 12-digit account ID, built here so this file holds none
  scaffold --iac opentofu --name zebra-infra "$p"; cd "$p" || return
  gitinit
  for f in live/dev/env.tf live/dev/versions.tf live/dev/.terraform.lock.hcl live/prod/env.tf live/prod/.terraform.lock.hcl \
           modules/s3-bucket/versions.tf modules/s3-bucket/variables.tf modules/s3-bucket/outputs.tf modules/s3-bucket/README.md \
           modules/s3-bucket/tests/bucket.tftest.hcl bootstrap/github_oidc.tf bootstrap/.terraform.lock.hcl policy/module_boundaries.rego \
           policy/required_tags.rego docs/runbooks/bootstrap.md docs/runbooks/plan-apply.md docs/runbooks/drift.md .claude/rules/opentofu.md \
           .github/workflows/pr-checks.yml .github/workflows/apply.yml .github/workflows/drift.yml .github/dependabot.yml; do
    [ -f "$f" ] || { okf=false; bad "iac file missing: $f"; }
  done; $okf && ok "layout: live/dev + live/prod roots, modules/ with tests, bootstrap/, policy/, runbooks, GitHub workflows"
  [ ! -e Dockerfile ] && [ ! -e scripts/container.sh ] && [ ! -e docs/runbooks/runtime.md ] && [ ! -e docs/domain ] && [ ! -e .dockerignore ] \
    && ok "no Dockerfile, runtime contract or DDD docs" || bad "an infrastructure repo got app pieces"
  grep -q 'project = "zebra-infra"' bootstrap/env.tf && grep -q 'project     = "zebra-infra"' live/prod/env.tf && ! grep -rq '__PROJECT_NAME__' . --exclude-dir=.git \
    && ok "project name filled into the roots" || bad "project name placeholder left"
  [ "$(jq -r '.iac + " " + .lang' .agentic-standard.json)" = "opentofu none" ] && [ "$(head -1 .claude/arch-tests.cmd)" = "scripts/check.sh policy" ] \
    && ok "stamp records iac: opentofu; the Stop hook runs the policy step" || bad "iac stamp or arch-tests.cmd"
  grep -q 'package-ecosystem: opentofu' .github/dependabot.yml && grep -q 'environment: prod' .github/workflows/apply.yml \
    && grep -q 'id-token: write' .github/workflows/pr-checks.yml && grep -q "vars.AWS_PLAN_ROLE_ARN != ''" .github/workflows/pr-checks.yml \
    && grep -q 'detailed-exitcode' .github/workflows/drift.yml && ok "CI: OIDC plan (skipped without the role variable), apply behind environment prod, drift, dependabot opentofu" \
    || bad "iac workflows"

  if quiet scripts/install-tools.sh; then ok "installer fetches the pinned, checksum-verified tofu (OpenTofu repo detected)"
  else bad "install-tools"; show_log; cd "$here" || return; return; fi
  info "$(.tools/bin/tofu version 2>/dev/null | head -1) / trivy $(.tools/bin/trivy --version 2>/dev/null | head -1 | awk '{print $2}')"
  commit_all
  gate_clean

  echo "== iac: every planted mistake is caught"
  plant_id "public S3 bucket (public-read ACL, no public access block)" AWS-0092 live/dev/planted.tf \
    $'resource "aws_s3_bucket" "open" {\n  bucket = "open-bucket"\n}\n\nresource "aws_s3_bucket_acl" "open" {\n  bucket = aws_s3_bucket.open.id\n  acl    = "public-read"\n}' $P
  plant_id "S3 bucket without a public access block" AWS-0086 live/dev/planted.tf \
    $'resource "aws_s3_bucket" "bare" {\n  bucket = "bare-bucket"\n}' $P
  plant_id "unencrypted storage (EBS volume)" AWS-0026 live/dev/planted.tf \
    $'resource "aws_ebs_volume" "data" {\n  availability_zone = "us-east-1a"\n  size              = 10\n}' $P
  plant_id "0.0.0.0/0 ingress on 22" AWS-0107 live/dev/planted.tf \
    $'resource "aws_security_group" "ssh" {\n  description = "ssh"\n  ingress {\n    description = "ssh"\n    from_port   = 22\n    to_port     = 22\n    protocol    = "tcp"\n    cidr_blocks = ["0.0.0.0/0"]\n  }\n}' $P
  plant_id "0.0.0.0/0 ingress on 22 (standalone rule)" APS-IAC-0003 live/dev/planted.tf \
    $'resource "aws_security_group_rule" "ssh" {\n  type              = "ingress"\n  security_group_id = "sg-12345678"\n  from_port         = 0\n  to_port           = 1024\n  protocol          = "tcp"\n  cidr_blocks       = ["10.0.0.0/8", "0.0.0.0/0"]\n}' $P
  plant_id "0.0.0.0/0 ingress on 3389" APS-IAC-0003 live/dev/planted.tf \
    $'resource "aws_vpc_security_group_ingress_rule" "rdp" {\n  security_group_id = "sg-12345678"\n  description       = "rdp"\n  from_port         = 3389\n  to_port           = 3389\n  ip_protocol       = "tcp"\n  cidr_ipv4         = "0.0.0.0/0"\n}' $P
  plant_id "IAM policy allowing *:*" APS-IAC-0004 live/dev/planted.tf \
    $'resource "aws_iam_policy" "admin" {\n  name = "admin"\n  policy = jsonencode({\n    Version = "2012-10-17"\n    Statement = [{ Effect = "Allow", Action = "*:*", Resource = "*" }]\n  })\n}' $P
  plant_id "inline role policy allowing * (policy document)" APS-IAC-0004 live/dev/planted.tf \
    $'data "aws_iam_policy_document" "all" {\n  statement {\n    actions   = ["*"]\n    resources = ["*"]\n  }\n}\n\nresource "aws_iam_role" "ci" {\n  name               = "ci"\n  assume_role_policy = "{}"\n}\n\nresource "aws_iam_role_policy" "all" {\n  name   = "all"\n  role   = aws_iam_role.ci.name\n  policy = data.aws_iam_policy_document.all.json\n}' $P
  cp live/dev/providers.tf "$tmp/providers.tf.bak"; grep -v 'Owner' "$tmp/providers.tf.bak" > live/dev/providers.tf
  if quiet $P; then bad "missing required tag (not caught)"; elif grep -q 'APS-IAC-0002' "$tmp/last.log" && grep -q 'Owner' "$tmp/last.log"; then ok "missing required tag: Owner (APS-IAC-0002)"; else bad "missing tag: wrong failure"; show_log; fi
  cp "$tmp/providers.tf.bak" live/dev/providers.tf
  plant_id "literal account ID outside env.tf" "literal AWS account ID outside env.tf" live/dev/planted.tf \
    "$(printf 'locals {\n  other_account = "%s"\n}' "$acct")" $P
  plant_id "provider block inside a module" APS-IAC-0001 modules/s3-bucket/planted.tf \
    $'provider "aws" {\n  region = "us-east-1"\n}' $P
  mkdir -p modules/network && printf 'variable "cidr" {\n  type = string\n}\n' > modules/network/variables.tf
  plant_id "module calling a sibling module by relative path" APS-IAC-0001 modules/s3-bucket/planted.tf \
    $'module "network" {\n  source = "../network"\n  cidr   = "10.0.0.0/16"\n}' $P
  rm -rf modules/network
  plant_id "module reading another module's files" "reaches outside its own directory" modules/s3-bucket/planted.tf \
    $'locals {\n  shared = file("${path.module}/../network/policy.json")\n}' $P
  plant "unformatted file" live/dev/planted.tf $'locals {\n  a="x"\n    b = "y"\n}' scripts/check.sh format
  plant "invalid reference (tofu validate)" live/dev/planted.tf $'output "x" {\n  value = aws_s3_bucket.nope.id\n}' scripts/check.sh validate
  cp modules/s3-bucket/main.tf "$tmp/main.tf.bak"; sed '/versioning_configuration {/,/}/ s/"Enabled"/"Suspended"/' "$tmp/main.tf.bak" > modules/s3-bucket/main.tf
  if quiet scripts/check.sh test; then bad "module test (versioning off not caught)"; elif grep -q 'Versioning must be enabled' "$tmp/last.log"; then ok "module change that breaks a tested setting (tofu test, mocked provider)"; else bad "module test: wrong failure"; show_log; fi
  cp "$tmp/main.tf.bak" modules/s3-bucket/main.tf
  local h; h=$(curl -fsSL https://registry.opentofu.org/v1/providers/hashicorp/aws/"$(awk '/version/ {gsub(/"/,"",$3); print $3; exit}' live/dev/.terraform.lock.hcl)"/download/linux/amd64 \
    | python3 -c 'import json,sys; print([x for x in json.load(sys.stdin)["packages"]["darwin_arm64"]["hashes"] if x.startswith("h1:")][0])')
  cp live/dev/.terraform.lock.hcl "$tmp/lock.bak"; grep -vF "\"$h\"" "$tmp/lock.bak" > live/dev/.terraform.lock.hcl
  if [ -n "$h" ] && ! cmp -s "$tmp/lock.bak" live/dev/.terraform.lock.hcl; then
    if quiet scripts/check.sh lockfile; then bad "lock file missing darwin_arm64 (not caught)"; elif grep -q 'on darwin_arm64' "$tmp/last.log"; then ok "lock file missing a platform (darwin_arm64)"; else bad "lockfile: wrong failure"; show_log; fi
  else bad "couldn't remove the darwin_arm64 hash to plant the lock file mistake"; fi
  cp "$tmp/lock.bak" live/dev/.terraform.lock.hcl
  fake_secret | sed 's/ = \(.*\)$/ = "\1"/' > live/dev/secrets.auto.tfvars
  if quiet scripts/check.sh security; then bad "hard-coded secret (not caught)"; else ok "hard-coded secret in a tfvars file (gitleaks)"; fi
  rm -f live/dev/secrets.auto.tfvars
  mkdir -p modules/s3-bucket && printf 'provider "aws" {\n  region = "us-east-1"\n}\n' > modules/s3-bucket/planted.tf
  expect_exit "Stop hook feeds a policy violation back to the agent" 2 "$(printf '{"stop_hook_active":false}' | CLAUDE_PROJECT_DIR="$p" .claude/hooks/arch_tests_on_stop.sh >/dev/null 2>&1; echo $?)"
  rm -f modules/s3-bucket/planted.tf
  expect_exit "Stop hook passes once it's fixed" 0 "$(printf '{"stop_hook_active":false}' | CLAUDE_PROJECT_DIR="$p" .claude/hooks/arch_tests_on_stop.sh >/dev/null 2>&1; echo $?)"
  quiet scripts/check.sh && ok "the gate passes again after every planted mistake is removed" || { bad "gate after cleanup"; show_log; }

  echo "== iac: doctor and option errors"
  "$here/doctor.sh" --json . > "$tmp/doc.json"
  [ "$(jq -r '[.checks[] | select(.status == "fail") | .id] | join(",")' "$tmp/doc.json")" = "agents-md" ] \
    && [ "$(jq -r '[.checks[] | select(.id == "arch-tests" or .id == "lockfile") | .status] | join(",")' "$tmp/doc.json")" = "pass,pass" ] \
    && ! jq -e '.checks[] | select(.id == "container")' "$tmp/doc.json" >/dev/null \
    && ok "doctor: policy checks and lock files recognised, no Dockerfile warning (only AGENTS.md unfilled fails)" \
    || { bad "doctor on an iac repo"; jq -c '[.checks[] | select(.status != "pass") | {id, status}]' "$tmp/doc.json"; }
  local o
  for o in "--lang go" "--framework django" "--deploy k8s" "--addons postgres" "--ddd" "--ci gitlab" "--ci buildkite"; do
    # shellcheck disable=SC2086 # o is a list of flags
    if "$here/scaffold.sh" --iac opentofu $o "$tmp/iac-bad" >"$tmp/last.log" 2>&1; then bad "--iac opentofu $o accepted"
    elif grep -q -- '--iac opentofu' "$tmp/last.log" && [ ! -e "$tmp/iac-bad" ]; then ok "rejects --iac opentofu $o with a clear error"
    else bad "--iac opentofu $o: unclear error"; show_log; fi
  done
  if "$here/scaffold.sh" --iac terraform "$tmp/iac-bad2" >"$tmp/last.log" 2>&1; then bad "--iac terraform accepted"; else grep -q "unknown --iac 'terraform'" "$tmp/last.log" && ok "rejects an unknown --iac (Terraform is not supported: BUSL)"; fi
  cd "$here" || return
}
