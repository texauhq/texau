#!/bin/sh
# Run by terraform_data.deploy (local-exec). Runs /usr/local/bin/texau-deploy
# on the instance through SSM Run Command and waits for it.
# Env: AWS_REGION, AWS_PROFILE (may be empty), INSTANCE_ID, BACKEND_URL, COMMIT,
# DEPLOY_SCRIPT (local path of files/texau-deploy.sh).
set -eu

case "$COMMIT" in
  *[!0-9a-f]*) echo "Expected a full Git SHA" >&2; exit 1 ;;
esac
[ "${#COMMIT}" = 40 ] || { echo "Expected a full Git SHA" >&2; exit 1; }

[ -n "${AWS_PROFILE:-}" ] || unset AWS_PROFILE

echo "Waiting for the SSM agent on $INSTANCE_ID ..."
i=0
until [ "$(aws ssm describe-instance-information \
  --filters "Key=InstanceIds,Values=$INSTANCE_ID" \
  --query 'InstanceInformationList[0].PingStatus' --output text 2>/dev/null)" = "Online" ]; do
  i=$((i + 1))
  if [ "$i" -gt 90 ]; then
    echo "SSM agent did not come online after 15 minutes" >&2
    exit 1
  fi
  sleep 10
done

echo "Deploying commit $COMMIT (first deploy builds the images: about 5-10 minutes) ..."
# Ship the current deploy script with every run, so changes to
# files/texau-deploy.sh reach an existing instance.
script_b64=$(base64 < "$DEPLOY_SCRIPT" | tr -d '\n')
params=$(jq -n --arg b64 "$script_b64" --arg commit "$COMMIT" '{
  commands: [
    "cloud-init status --wait >/dev/null || true",
    ("echo " + $b64 + " | base64 -d > /usr/local/bin/texau-deploy && chmod 755 /usr/local/bin/texau-deploy"),
    ("/usr/local/bin/texau-deploy " + $commit)
  ],
  executionTimeout: ["3600"]
}')
cmd_id=$(aws ssm send-command \
  --instance-ids "$INSTANCE_ID" \
  --document-name AWS-RunShellScript \
  --comment "texau deploy ${COMMIT}" \
  --timeout-seconds 600 \
  --parameters "$params" \
  --query Command.CommandId --output text)

status=Pending
i=0
while :; do
  status=$(aws ssm get-command-invocation --command-id "$cmd_id" --instance-id "$INSTANCE_ID" \
    --query Status --output text 2>/dev/null || echo Pending)
  case "$status" in
    Pending | InProgress | Delayed) ;;
    *) break ;;
  esac
  i=$((i + 1))
  if [ "$i" -gt 400 ]; then
    echo "Deploy still running after 66 minutes; check: aws ssm get-command-invocation --command-id $cmd_id --instance-id $INSTANCE_ID" >&2
    exit 1
  fi
  sleep 10
done

aws ssm get-command-invocation --command-id "$cmd_id" --instance-id "$INSTANCE_ID" \
  --query StandardOutputContent --output text | tail -n 40
if [ "$status" != "Success" ]; then
  echo "---- stderr ----" >&2
  aws ssm get-command-invocation --command-id "$cmd_id" --instance-id "$INSTANCE_ID" \
    --query StandardErrorContent --output text | tail -n 40 >&2
  echo "Deploy failed: $status (command $cmd_id)" >&2
  exit 1
fi

# The instance already checked localhost. This checks the public URL, which
# only works if this machine is inside allowed_cidrs, so it only warns.
i=0
until curl -fsS -o /dev/null --max-time 5 "$BACKEND_URL/api/v1/config"; do
  i=$((i + 1))
  if [ "$i" -gt 18 ]; then
    echo "Warning: $BACKEND_URL is not reachable from this machine (allowed_cidrs?)" >&2
    exit 0
  fi
  sleep 10
done
echo "Backend is up: $BACKEND_URL"
