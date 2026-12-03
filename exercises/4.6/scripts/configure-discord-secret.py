#!/usr/bin/env python3
"""Read the webhook privately; send the Secret to kubectl via stdin, never argv."""
import getpass
import json
import subprocess
import urllib.parse

webhook = getpass.getpass('Discord incoming webhook URL (hidden): ').strip()
url = urllib.parse.urlsplit(webhook)
if url.scheme != 'https' or url.hostname != 'discord.com' or not url.path.startswith('/api/webhooks/') or url.username or url.password or url.query or url.fragment:
    raise SystemExit('Expected an HTTPS Discord incoming webhook URL.')
secret = {'apiVersion': 'v1', 'kind': 'Secret', 'metadata': {'name': 'discord-webhook', 'namespace': 'project'}, 'type': 'Opaque', 'stringData': {'DISCORD_WEBHOOK_URL': webhook}}
# Server-side apply avoids embedding the Secret in the last-applied annotation.
subprocess.run(['kubectl', '--context', 'k3d-k3s-default', 'apply', '--server-side', '--field-manager=discord-secret-setup', '-f', '-'], input=json.dumps(secret), text=True, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
print('Secret discord-webhook configured in project. URL was not printed or saved to a file.')
