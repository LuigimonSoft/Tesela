#!/usr/bin/env bash
# (Re)builds and verifies the joint Tesela<->AXIOM certificate from the files under crosscheck/.
set -euo pipefail; cd "$(dirname "$0")/.."
mkdir -p bin; go build -o bin/tcore ./cmd/tcore
bin/tcore cross-evidence -root . -config crosscheck/cross-config.json -env-kind "${ENVKIND:-virtualized}" -out crosscheck/cross-evidence.json
bin/tcore verify-cert -root . crosscheck/cross-evidence.json | tee crosscheck/cross-verdict.json | python3 -c "
import json,sys; v=json.load(sys.stdin); print('all_current:',v['all_current']); [print(' ',i['id'],i['state'],i['property']) for i in v['items']]"
