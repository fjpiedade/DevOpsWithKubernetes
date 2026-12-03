#!/usr/bin/env python3
"""Create/update synthetic tasks and compare publisher/subscriber event IDs.
Requires six Ready broadcasters and the Discord Secret. Sends real messages.
"""
import collections
import datetime
import json
from pathlib import Path
import re
import subprocess
import time
import urllib.request

CTX = ['kubectl', '--context', 'k3d-k3s-default', '-n', 'project']

def kubectl(*args):
    return subprocess.check_output(CTX + list(args), text=True)

def request(method, path, body=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request('http://localhost:8081' + path, data=data, method=method,
                                 headers={'Content-Type': 'application/json'})
    with urllib.request.urlopen(req, timeout=15) as response:
        return json.load(response)

pods = json.loads(kubectl('get', 'pods', '-l', 'app=broadcaster', '-o', 'json'))['items']
ready = [p for p in pods if any(c['type']=='Ready' and c['status']=='True' for c in p['status'].get('conditions', []))]
assert len(ready) == 6, f'Expected 6 Ready broadcasters; found {len(ready)}'
before = request('GET', '/todos')
start = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec='seconds').replace('+00:00', 'Z')
marker = 'Exercise 4.6 verification ' + str(int(time.time()))
created = []
# Pace calls to avoid Discord webhook rate limits shared by the replicas.
for i in range(6):
    todo = request('POST', '/todos', {'text': f'{marker} task {i+1}'})
    created.append(todo['id'])
    time.sleep(2)
    updated = request('PUT', f'/todos/{todo["id"]}', {'done': True})
    assert updated['done'] is True
    time.sleep(2)

# An invalid update must not generate a notification.
try:
    request('PUT', f'/todos/{created[0]}', {'done': 'invalid'})
    raise AssertionError('Invalid update accepted')
except urllib.error.HTTPError as error:
    assert error.code == 400

def publisher_events():
    logs = kubectl('logs', 'deployment/todo-backend', '--since-time=' + start)
    pattern = r'event_id=(\w+) subject=(todos\.\w+) todo_id=(\d+) status=published'
    return [(e, s) for e, s, tid in re.findall(pattern, logs) if int(tid) in created]

def subscriber_events():
    logs = kubectl('logs', '-l', 'app=broadcaster', '--all-containers=true', '--prefix=true', '--tail=-1', '--since-time=' + start)
    return re.findall(r'event_id=(\w+) subject=(todos\.\w+) pod=(\S+) status=delivered', logs)

published = publisher_events()
assert len(published) == 12, f'Expected 12 published events, got {len(published)}'
expected = {e for e, _ in published}
deadline = time.monotonic() + 30
while True:
    delivered = [(e, s, p) for e, s, p in subscriber_events() if e in expected]
    if len(delivered) >= 12 or time.monotonic() >= deadline:
        break
    time.sleep(2)
counts = collections.Counter(e for e, _, _ in delivered)
assert set(counts) == expected, f'Missing {len(expected-set(counts))} events'
assert all(c == 1 for c in counts.values()), 'Duplicate delivery detected'
after = request('GET', '/todos')
existing = {t['id']: t for t in after}
assert all(existing[t['id']] == t for t in before), 'Existing task changed'
assert all(existing[i]['done'] for i in created)
result = {'checked_at': start, 'ready_replicas': 6, 'published': 12, 'delivered': len(delivered),
          'duplicates': 0, 'workers_used': len({p for _, _, p in delivered}), 'created_todo_ids': created,
          'original_tasks_preserved': len(before)}
print(json.dumps(result, indent=2))
Path('/tmp/ex46-delivery-result.json').write_text(json.dumps(result, indent=2))
