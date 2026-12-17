"""Keep one Hub session per service. Never persist a password here."""
import json
import os
import tempfile
from pathlib import Path
from urllib.parse import urlsplit

NAMES = ('modemdeck_session', 'modemdeck_csrf')

def login(session, origin, username, password, directory):
    host = urlsplit(origin).hostname
    if not origin.startswith('https://') or not host:
        raise ValueError('HTTPS origin required')
    directory = Path(directory)
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    if directory.stat().st_mode & 0o077 or directory.is_symlink():
        raise PermissionError('private directory required')
    cache = directory / 'hub-session.json'
    endpoint = origin + '/api/v1/session'
    options = dict(timeout=(4, 12), allow_redirects=False)
    session.headers.update({'Origin': origin, 'Referer': origin + '/'})
    session.cookies.clear()
    try:
        saved = json.loads(cache.read_text())
    except (FileNotFoundError, ValueError):
        saved = {}
    if saved.get('origin') == origin and saved.get('user') == username:
        if all(saved.get(k) for k in NAMES):
            for k in NAMES:
                session.cookies.set(k, saved[k], domain=host, path='/', secure=True)
            r = session.get(endpoint, **options)
            if r.status_code not in (200,401):
                raise RuntimeError('could not verify saved session')
            if r.status_code == 200 and r.json().get('authenticated'):
                session.headers['X-ModemDeck-CSRF'] = r.json()['csrf_token']
                return r.json(), True
    session.cookies.clear()
    r = session.post(endpoint, json={'username': username, 'password': password}, **options)
    if r.status_code != 200 or not r.json().get('authenticated'):
        raise RuntimeError('login failed')
    values = {k: r.cookies[k] for k in NAMES}
    with tempfile.NamedTemporaryFile('w', dir=directory, delete=False) as f:
        json.dump(dict(values, user=username, origin=origin), f)
    os.replace(f.name, cache)
    session.headers['X-ModemDeck-CSRF'] = r.json()['csrf_token']
    return r.json(), False
